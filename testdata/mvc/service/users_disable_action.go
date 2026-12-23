package service

import (
	"context"
	"example.org/shop/internal/dto"
	"example.org/shop/internal/model"
	"example.org/shop/internal/repository"
)

func (s *UserService) Disable(ctx context.Context, req *dto.UsersDisableRequest) (*dto.UsersDisableResponse, error) {
	status := model.UserDisabled
	user, err := s.repo.Patch(ctx, req.ID, repository.UserPatch{Status: &status})
	if err != nil {
		return nil, userError(err)
	}
	return userResponse(user), nil
}
