package grpc

import (
	commonv1 "github.com/suprt/trading/proto/common/v1"
	userv1 "github.com/suprt/trading/proto/user/v1"
	"github.com/suprt/trading/user-service/internal/core/domain"
	er "github.com/suprt/trading/user-service/internal/core/errors"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func roleToProto(r domain.Role) commonv1.Role {
	switch r {
	case domain.RoleUser:
		return commonv1.Role_ROLE_USER
	case domain.RoleTrader:
		return commonv1.Role_ROLE_TRADER
	case domain.RoleAdmin:
		return commonv1.Role_ROLE_ADMIN
	default:
		return commonv1.Role_ROLE_UNSPECIFIED
	}
}

func roleFromProto(r commonv1.Role) (domain.Role, error) {
	switch r {
	case commonv1.Role_ROLE_USER:
		return domain.RoleUser, nil
	case commonv1.Role_ROLE_TRADER:
		return domain.RoleTrader, nil
	case commonv1.Role_ROLE_ADMIN:
		return domain.RoleAdmin, nil
	default:
		return "", er.ErrInvalidRole
	}
}

func userToProto(u *domain.User) *userv1.User {
	roles := make([]commonv1.Role, len(u.Roles))
	for i, role := range u.Roles {
		roles[i] = roleToProto(role)
	}
	return &userv1.User{
		Id:           string(u.ID),
		Email:        u.Email,
		Username:     u.Username,
		Roles:        roles,
		RolesVersion: u.RolesVersion,
		CreatedAt:    timestamppb.New(u.CreatedAt),
		UpdatedAt:    timestamppb.New(u.UpdatedAt),
	}
}
