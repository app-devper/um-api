package repository

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestUserObjectIdCallsEveryMalformedIdTheSame(t *testing.T) {
	for _, id := range []string{"", "short", "zzzzzzzzzzzzzzzzzzzzzzzz"} {
		if _, err := userObjectId(id); !errors.Is(err, primitive.ErrInvalidHex) || !UserGone(err) {
			t.Errorf("%q: got %v, want ErrInvalidHex", id, err)
		}
	}
	if _, err := userObjectId(primitive.NewObjectID().Hex()); err != nil {
		t.Errorf("valid id: %v", err)
	}
}

func TestReadUserTellsGoneFromAnOutage(t *testing.T) {
	down := errors.New("server selection timeout")
	cases := []struct {
		name  string
		doc   bson.M
		err   error
		gone  bool
		fails bool
	}{
		{"stored", bson.M{"username": "alice"}, nil, false, false},
		{"none", bson.M{}, mongo.ErrNoDocuments, true, true},
		{"unreadable", bson.M{"username": bson.M{"not": "a string"}}, nil, true, true},
		{"store down", bson.M{}, down, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := readUser(mongo.NewSingleResultFromDocument(c.doc, c.err, nil))
			if (err != nil) != c.fails || UserGone(err) != c.gone {
				t.Fatalf("err %v gone %v, want fails %v gone %v", err, UserGone(err), c.fails, c.gone)
			}
		})
	}
}
