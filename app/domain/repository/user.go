package repository

import (
	"errors"
	"fmt"
	"time"
	"um/app/core/constant"
	"um/app/core/utils"
	"um/app/domain/model"
	"um/app/featues/request"
	"um/db"

	"github.com/sirupsen/logrus"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type userEntity struct {
	userRepo *mongo.Collection
}

type IUser interface {
	CreateIndex() (string, error)
	GetUsers() ([]model.User, error)
	GetUserAll(clientId string) ([]model.User, error)
	GetUserByUsername(username string) (*model.User, error)
	GetUserById(id string) (*model.User, error)
	GetUserByClientId(id string, clientId string) (*model.User, error)
	CreateUser(form request.User, role string) (*model.User, error)
	RemoveUserById(id string, clientId string) (*model.User, error)
	UpdateUserById(id string, clientId string, form request.UpdateUser) (*model.User, error)
	UpdateStatusById(id string, clientId string, form request.UpdateStatus) (*model.User, error)
	UpdateRoleById(id string, clientId string, form request.UpdateRole) (*model.User, error)
	ChangePassword(id string, clientId string, form request.ChangePassword) (*model.User, error)
	SetPassword(id string, clientId string, form request.SetPassword) (*model.User, error)
}

var errUserUnreadable = errors.New("user record unreadable")

// UserGone reports whether err means no usable User is there: none is stored,
// the id is malformed, or the record is unreadable. Any other error means the
// store could not answer.
func UserGone(err error) bool {
	return errors.Is(err, mongo.ErrNoDocuments) || errors.Is(err, primitive.ErrInvalidHex) || errors.Is(err, errUserUnreadable)
}

// userObjectId parses an id. The driver returns ErrInvalidHex only for a wrong
// length; a bad character is the same mistake.
func userObjectId(id string) (primitive.ObjectID, error) {
	objId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return objId, fmt.Errorf("%w: %v", primitive.ErrInvalidHex, err)
	}
	return objId, nil
}

func readUser(found *mongo.SingleResult) (*model.User, error) {
	if err := found.Err(); err != nil {
		return nil, err
	}
	user := model.User{}
	if err := found.Decode(&user); err != nil {
		return nil, fmt.Errorf("%w: %v", errUserUnreadable, err)
	}
	return &user, nil
}

func NewUserEntity(resource *db.Resource) IUser {
	userRepo := resource.UmDb.Collection("users")
	entity := &userEntity{userRepo: userRepo}
	_, _ = entity.CreateIndex()
	return entity
}

func (entity *userEntity) CreateIndex() (string, error) {
	ctx, cancel := utils.InitContext()
	defer cancel()
	mod := mongo.IndexModel{
		Keys: bson.M{
			"username": 1,
		},
		Options: options.Index().SetUnique(true),
	}
	ind, err := entity.userRepo.Indexes().CreateOne(ctx, mod)
	return ind, err
}

func (entity *userEntity) GetUsers() (items []model.User, err error) {
	logrus.Info("GetUsers")
	ctx, cancel := utils.InitContext()
	defer cancel()
	sort := options.Find().SetSort(bson.D{{Key: "clientId", Value: 1}, {Key: "username", Value: 1}})
	cursor, err := entity.userRepo.Find(ctx, bson.M{}, sort)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		user := model.User{}
		err = cursor.Decode(&user)
		if err != nil {
			logrus.Error(err)
			logrus.Info(cursor.Current)
		} else {
			items = append(items, user)
		}
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.User{}
	}
	return items, nil
}

func (entity *userEntity) GetUserAll(clientId string) (items []model.User, err error) {
	logrus.Info("GetUserAll")
	ctx, cancel := utils.InitContext()
	defer cancel()
	sort := options.Find().SetSort(bson.D{{Key: "clientId", Value: 1}, {Key: "username", Value: 1}})
	cursor, err := entity.userRepo.Find(ctx, bson.M{"clientId": clientId, "role": bson.M{"$ne": constant.SUPER}}, sort)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	for cursor.Next(ctx) {
		user := model.User{}
		err = cursor.Decode(&user)
		if err != nil {
			logrus.Error(err)
			logrus.Info(cursor.Current)
		} else {
			items = append(items, user)
		}
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.User{}
	}
	return items, nil
}

func (entity *userEntity) GetUserByUsername(username string) (*model.User, error) {
	logrus.Info("GetUserByUsername")
	ctx, cancel := utils.InitContext()
	defer cancel()
	return readUser(entity.userRepo.FindOne(ctx, bson.M{"username": utils.NormalizeUsername(username)}))
}

func (entity *userEntity) CreateUser(form request.User, role string) (*model.User, error) {
	logrus.Info("CreateUser")
	ctx, cancel := utils.InitContext()
	defer cancel()

	hashed, err := utils.HashPassword(form.Password)
	if err != nil {
		return nil, err
	}

	userId := primitive.NewObjectID()
	createdBy := userId
	if form.CreatedBy != "" {
		createdBy, _ = primitive.ObjectIDFromHex(form.CreatedBy)
	}
	user := model.User{
		Id:          userId,
		FirstName:   form.FirstName,
		LastName:    form.LastName,
		Username:    utils.NormalizeUsername(form.Username),
		ClientId:    form.ClientId,
		Password:    hashed,
		Role:        role,
		Status:      constant.ACTIVE,
		CreatedBy:   createdBy,
		CreatedDate: time.Now(),
		UpdatedBy:   createdBy,
		UpdatedDate: time.Now(),
	}
	_, err = entity.userRepo.InsertOne(ctx, user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (entity *userEntity) GetUserById(id string) (*model.User, error) {
	logrus.Info("GetUserById")
	ctx, cancel := utils.InitContext()
	defer cancel()
	objId, err := userObjectId(id)
	if err != nil {
		return nil, err
	}
	return readUser(entity.userRepo.FindOne(ctx, bson.M{"_id": objId}))
}

func (entity *userEntity) GetUserByClientId(id string, clientId string) (*model.User, error) {
	logrus.Info("GetUserByClientId")
	ctx, cancel := utils.InitContext()
	defer cancel()
	user := model.User{}
	objId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	filter := bson.M{"_id": objId}
	if clientId != "" {
		filter["clientId"] = clientId
	}
	err = entity.userRepo.FindOne(ctx, filter).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (entity *userEntity) RemoveUserById(id string, clientId string) (*model.User, error) {
	logrus.Info("RemoveUserById")
	ctx, cancel := utils.InitContext()
	defer cancel()
	user := model.User{}
	objId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	filter := bson.M{"_id": objId}
	if clientId != "" {
		filter["clientId"] = clientId
	}
	err = entity.userRepo.FindOne(ctx, filter).Decode(&user)
	if err != nil {
		return nil, err
	}
	_, err = entity.userRepo.DeleteOne(ctx, filter)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (entity *userEntity) UpdateUserById(id string, clientId string, form request.UpdateUser) (*model.User, error) {
	logrus.Info("UpdateUserById")
	ctx, cancel := utils.InitContext()
	defer cancel()
	objId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	updatedBy, _ := primitive.ObjectIDFromHex(form.UpdatedBy)

	set := bson.M{
		"firstName":   form.FirstName,
		"lastName":    form.LastName,
		"email":       form.Email,
		"phone":       form.Phone,
		"updatedBy":   updatedBy,
		"updatedDate": time.Now(),
	}
	filter := bson.M{"_id": objId}
	if clientId != "" {
		filter["clientId"] = clientId
	}
	isReturnNewDoc := options.After
	opts := &options.FindOneAndUpdateOptions{ReturnDocument: &isReturnNewDoc}
	user := model.User{}
	err = entity.userRepo.FindOneAndUpdate(ctx, filter, bson.M{"$set": set}, opts).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (entity *userEntity) UpdateStatusById(id string, clientId string, form request.UpdateStatus) (*model.User, error) {
	logrus.Info("UpdateStatusById")
	ctx, cancel := utils.InitContext()
	defer cancel()
	objId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	updatedBy, _ := primitive.ObjectIDFromHex(form.UpdatedBy)

	set := bson.M{
		"status":      form.Status,
		"updatedBy":   updatedBy,
		"updatedDate": time.Now(),
	}
	filter := bson.M{"_id": objId}
	if clientId != "" {
		filter["clientId"] = clientId
	}
	isReturnNewDoc := options.After
	opts := &options.FindOneAndUpdateOptions{ReturnDocument: &isReturnNewDoc}
	user := model.User{}
	err = entity.userRepo.FindOneAndUpdate(ctx, filter, bson.M{"$set": set}, opts).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (entity *userEntity) UpdateRoleById(id string, clientId string, form request.UpdateRole) (*model.User, error) {
	logrus.Info("UpdateRoleById")
	ctx, cancel := utils.InitContext()
	defer cancel()
	objId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	updatedBy, _ := primitive.ObjectIDFromHex(form.UpdatedBy)

	set := bson.M{
		"role":        form.Role,
		"updatedBy":   updatedBy,
		"updatedDate": time.Now(),
	}
	filter := bson.M{"_id": objId}
	if clientId != "" {
		filter["clientId"] = clientId
	}
	isReturnNewDoc := options.After
	opts := &options.FindOneAndUpdateOptions{ReturnDocument: &isReturnNewDoc}
	user := model.User{}
	err = entity.userRepo.FindOneAndUpdate(ctx, filter, bson.M{"$set": set}, opts).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (entity *userEntity) ChangePassword(id string, clientId string, form request.ChangePassword) (*model.User, error) {
	logrus.Info("ChangePassword")
	ctx, cancel := utils.InitContext()
	defer cancel()
	objId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	hashed, err := utils.HashPassword(form.NewPassword)
	if err != nil {
		return nil, err
	}

	set := bson.M{
		"password":    hashed,
		"updatedBy":   objId,
		"updatedDate": time.Now(),
	}
	filter := bson.M{"_id": objId}
	if clientId != "" {
		filter["clientId"] = clientId
	}
	isReturnNewDoc := options.After
	opts := &options.FindOneAndUpdateOptions{ReturnDocument: &isReturnNewDoc}
	user := model.User{}
	err = entity.userRepo.FindOneAndUpdate(ctx, filter, bson.M{"$set": set}, opts).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (entity *userEntity) SetPassword(id string, clientId string, form request.SetPassword) (*model.User, error) {
	logrus.Info("SetPassword")
	ctx, cancel := utils.InitContext()
	defer cancel()
	objId, err := primitive.ObjectIDFromHex(id)
	if err != nil {
		return nil, err
	}
	updatedBy, _ := primitive.ObjectIDFromHex(form.UpdatedBy)
	hashed, err := utils.HashPassword(form.Password)
	if err != nil {
		return nil, err
	}

	set := bson.M{
		"password":    hashed,
		"updatedBy":   updatedBy,
		"updatedDate": time.Now(),
	}
	filter := bson.M{"_id": objId}
	if clientId != "" {
		filter["clientId"] = clientId
	}
	isReturnNewDoc := options.After
	opts := &options.FindOneAndUpdateOptions{ReturnDocument: &isReturnNewDoc}
	user := model.User{}
	err = entity.userRepo.FindOneAndUpdate(ctx, filter, bson.M{"$set": set}, opts).Decode(&user)
	if err != nil {
		return nil, err
	}
	return &user, nil
}
