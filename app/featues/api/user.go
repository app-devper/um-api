package api

import (
	"um/app/domain/repository"
	"um/app/domain/usecase"
	"um/app/domain/useradmin"
	"um/middlewares"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
)

func ApplyUserAPI(
	protected *gin.RouterGroup,
	userEntity repository.IUser,
	admin *useradmin.Admin,
	rdb *redis.Client,
) {

	route := protected.Group("/user")

	route.GET("/info", usecase.GetUserInfo(userEntity))
	route.PUT("/info", usecase.UpdateUserInfo(userEntity))
	// Old-password guesses share the per-User password-check budget.
	route.PUT("/change-password",
		middlewares.PasswordCheckLimiter(rdb),
		usecase.ChangePassword(admin),
	)

	route.GET("", usecase.GetUserList(admin))
	route.GET("/rules", usecase.GetUserRules())
	route.POST("", usecase.AddUserByRole(admin))
	route.GET("/:id", usecase.GetUserById(admin))
	route.DELETE("/:id", usecase.DeleteUserById(admin))
	route.PUT("/:id", usecase.UpdateUserById(admin))
	route.PATCH("/:id/status", usecase.UpdateStatusById(admin))
	route.PATCH("/:id/role", usecase.UpdateRoleById(admin))
	route.PATCH("/:id/set-password", usecase.SetPassword(admin))
	route.POST("/:id/unlock", usecase.UnlockUserById(admin))
}
