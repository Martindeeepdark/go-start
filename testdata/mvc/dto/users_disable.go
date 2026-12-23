package dto

type UsersDisableRequest struct {
	ID uint `json:"id" binding:"required"`
}

// Preserve the original public user fields without serializing a GORM model.
type UsersDisableResponse = UserResponse
