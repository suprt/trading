package domain

type Role string

const (
	RoleUser   Role = "USER"
	RoleTrader Role = "TRADER"
	RoleAdmin  Role = "ADMIN"
)

func RoleIncludes(userRole Role, required Role) bool {
	if userRole == required {
		return true
	}
	switch userRole {
	case RoleAdmin:
		return required == RoleTrader || required == RoleUser
	case RoleTrader:
		return required == RoleUser
	}
	return false
}
