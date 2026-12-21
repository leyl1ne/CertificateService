package auth

import "github.com/google/uuid"

func CanUploadCertificate(user User) bool {
	return user.Role == RoleAdmin || user.Role == RoleSeller
}

func CanListCertificates(user User) bool {
	return user.Role == RoleAdmin || user.Role == RoleSeller
}

func CanViewCompanyResource(user User, companyID uuid.UUID) bool {
	if user.Role == RoleAdmin {
		return true
	}

	if user.Role == RoleSeller && user.CompanyID != uuid.Nil && user.CompanyID == companyID {
		return true
	}

	return false
}

func CanManageCompanyResource(user User, companyID uuid.UUID) bool {
	if user.Role == RoleAdmin {
		return true
	}

	if user.Role == RoleSeller && user.CompanyID != uuid.Nil && user.CompanyID == companyID {
		return true
	}

	return false
}

func CanVerifyCertificate(user User) bool {
	return user.Role == RoleAdmin
}

func CanRevokeCertificate(user User) bool {
	return user.Role == RoleAdmin
}

func CanListExpiringCertificates(user User) bool {
	return user.Role == RoleAdmin
}

func CanManageCertificateTypes(user User) bool {
	return user.Role == RoleAdmin
}
