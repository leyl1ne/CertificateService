package certificate_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leyl1ne/CertificateService/internal/infra/registry"
	"github.com/leyl1ne/CertificateService/internal/model/auth"
	certificatemodel "github.com/leyl1ne/CertificateService/internal/model/certificate"
	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
	"github.com/leyl1ne/CertificateService/internal/service"
	"github.com/leyl1ne/CertificateService/internal/service/certificate"
	"github.com/leyl1ne/CertificateService/internal/service/certificate/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var (
	testAdminUser = auth.User{
		ID:   uuid.New(),
		Role: auth.RoleAdmin,
	}
	testSellerUser = auth.User{
		ID:        uuid.New(),
		CompanyID: uuid.New(),
		Role:      auth.RoleSeller,
	}
	testBuyerUser = auth.User{
		ID:        uuid.New(),
		CompanyID: uuid.New(),
		Role:      auth.RoleBuyer,
	}
)

func ctxWithUser(u auth.User) context.Context {
	return auth.ContextWithUser(context.Background(), u)
}

func dateUTC(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func strPtr(s string) *string {
	return &s
}

func statusPtr(s certificatemodel.Status) *certificatemodel.Status {
	return &s
}

// --- UploadCertificate ---

func Test_Service_UploadCertificate(t *testing.T) {
	now := time.Now().UTC()
	issued := dateUTC(2026, 1, 1)
	expires := dateUTC(2027, 1, 1)
	hash := "sha256:abc123"

	cases := []struct {
		name       string
		userInCtx  bool
		user       auth.User
		input      certificate.UploadCertificateInput
		typeByCode *certificatetypemodel.CertificateType
		typeErr    error
		createCert *certificatemodel.Certificate
		createErr  error
		expectErr  error
		expectVal  bool
		expectAny  bool
	}{
		{
			name:      "success — seller uploads certificate",
			userInCtx: true,
			user:      testSellerUser,
			input: certificate.UploadCertificateInput{
				CertificateType:   "quality",
				CertificateNumber: "EAC-2026-001",
				IssuedBy:          "Rosselkhoznadzor",
				IssuedAt:          issued,
				ExpiresAt:         expires,
				FileURL:           "s3://certs/eac.pdf",
				FileHash:          &hash,
			},
			typeErr: certificatetypemodel.ErrTypeNotFound,
			createCert: &certificatemodel.Certificate{
				ID:                uuid.New(),
				CompanyID:         testSellerUser.CompanyID,
				CertificateType:   "quality",
				CertificateNumber: "EAC-2026-001",
				IssuedBy:          "Rosselkhoznadzor",
				IssuedAt:          issued,
				ExpiresAt:         expires,
				Status:            certificatemodel.StatusSelfDeclared,
				Source:            certificatemodel.SourceSelfDeclared,
				FileURL:           "s3://certs/eac.pdf",
				FileHash:          &hash,
				UploadedBy:        testSellerUser.ID,
				CreatedAt:         now,
				UpdatedAt:         now,
			},
		},
		{
			name:      "forbidden — inactive certificate type in directory",
			userInCtx: true,
			user:      testSellerUser,
			input: certificate.UploadCertificateInput{
				CertificateType:   "quality",
				CertificateNumber: "EAC-2026-001",
				IssuedBy:          "Rosselkhoznadzor",
				IssuedAt:          issued,
				ExpiresAt:         expires,
				FileURL:           "s3://certs/eac.pdf",
			},
			typeByCode: &certificatetypemodel.CertificateType{
				Code:     "quality",
				IsActive: false,
			},
			expectErr: service.ErrCertificateTypeInactive,
		},
		{
			name:      "forbidden — buyer cannot upload",
			userInCtx: true,
			user:      testBuyerUser,
			input: certificate.UploadCertificateInput{
				CertificateType:   "quality",
				CertificateNumber: "EAC-2026-001",
				IssuedBy:          "Org",
				IssuedAt:          issued,
				ExpiresAt:         expires,
				FileURL:           "s3://certs/eac.pdf",
			},
			expectErr: service.ErrForbidden,
		},
		{
			name:      "forbidden — no user in context",
			userInCtx: false,
			expectErr: service.ErrForbidden,
		},
		{
			name:      "validation error — expires_at before issued_at",
			userInCtx: true,
			user:      testSellerUser,
			input: certificate.UploadCertificateInput{
				CertificateType:   "quality",
				CertificateNumber: "EAC-2026-001",
				IssuedBy:          "Org",
				IssuedAt:          expires,
				ExpiresAt:         issued,
				FileURL:           "s3://certs/eac.pdf",
			},
			typeErr:   certificatetypemodel.ErrTypeNotFound,
			expectVal: true,
		},
		{
			name:      "unexpected repo error",
			userInCtx: true,
			user:      testSellerUser,
			input: certificate.UploadCertificateInput{
				CertificateType:   "quality",
				CertificateNumber: "EAC-2026-001",
				IssuedBy:          "Org",
				IssuedAt:          issued,
				ExpiresAt:         expires,
				FileURL:           "s3://certs/eac.pdf",
			},
			typeErr:   certificatetypemodel.ErrTypeNotFound,
			createErr: errors.New("db error"),
			expectAny: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockRepo := mocks.NewRepository(t)
			if tc.userInCtx && auth.CanUploadCertificate(tc.user) && tc.user.CompanyID != uuid.Nil {
				mockRepo.On("GetCertificateTypeByCode", mock.Anything, tc.input.CertificateType).
					Return(tc.typeByCode, tc.typeErr).
					Once()

				if tc.expectErr == nil && !tc.expectVal {
					mockRepo.On("CreateCertificate", mock.Anything, mock.AnythingOfType("certificate.Certificate")).
						Return(tc.createCert, tc.createErr).
						Once()
				}
			}

			svc := certificate.NewService(mockRepo, registry.NewStubClient())
			ctx := context.Background()
			if tc.userInCtx {
				ctx = ctxWithUser(tc.user)
			}

			res, err := svc.UploadCertificate(ctx, tc.input)

			switch {
			case tc.expectErr != nil:
				require.ErrorIs(t, err, tc.expectErr)
				require.Nil(t, res)
			case tc.expectVal:
				var ve service.ValidationError
				require.ErrorAs(t, err, &ve)
				require.Nil(t, res)
			case tc.expectAny:
				require.Error(t, err)
				require.Nil(t, res)
			default:
				require.NoError(t, err)
				require.NotNil(t, res)
				require.Equal(t, tc.createCert.ID, res.ID)
				require.Equal(t, certificatemodel.StatusSelfDeclared, res.Status)
			}
		})
	}
}

// --- ListCertificates ---

func Test_Service_ListCertificates(t *testing.T) {
	cases := []struct {
		name            string
		userInCtx       bool
		user            auth.User
		filter          certificate.CertificateFilter
		expectCompanyID *uuid.UUID
		repoResult      *certificate.CertificateListResult
		repoErr         error
		expectErr       error
		expectVal       bool
		expectAny       bool
	}{
		{
			name:      "success — seller automatically scoped to own company",
			userInCtx: true,
			user:      testSellerUser,
			filter:    certificate.CertificateFilter{Status: statusPtr(certificatemodel.StatusVerified)},
			repoResult: &certificate.CertificateListResult{
				Certificates: []certificatemodel.Certificate{{ID: uuid.New(), CompanyID: testSellerUser.CompanyID}},
				Total:        1,
			},
			expectCompanyID: &testSellerUser.CompanyID,
		},
		{
			name:      "success — admin sees all companies",
			userInCtx: true,
			user:      testAdminUser,
			filter:    certificate.CertificateFilter{},
			repoResult: &certificate.CertificateListResult{
				Certificates: []certificatemodel.Certificate{{ID: uuid.New(), CompanyID: uuid.New()}},
				Total:        1,
			},
			expectCompanyID: nil,
		},
		{
			name:      "forbidden — buyer",
			userInCtx: true,
			user:      testBuyerUser,
			expectErr: service.ErrForbidden,
		},
		{
			name:      "forbidden — no user",
			userInCtx: false,
			expectErr: service.ErrForbidden,
		},
		{
			name:      "validation error — expiring_in_days out of range",
			userInCtx: true,
			user:      testAdminUser,
			filter:    certificate.CertificateFilter{ExpiringInDays: intPtr(400)},
			expectVal: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockRepo := mocks.NewRepository(t)
			if tc.expectErr == nil && !tc.expectVal {
				mockRepo.On("ListCertificates", mock.Anything, mock.MatchedBy(func(f certificate.CertificateFilter) bool {
					if tc.expectCompanyID == nil {
						return f.CompanyID == nil
					}
					return f.CompanyID != nil && *f.CompanyID == *tc.expectCompanyID
				}), 1, 20).Return(tc.repoResult, tc.repoErr).Once()
			}

			svc := certificate.NewService(mockRepo, registry.NewStubClient())
			ctx := context.Background()
			if tc.userInCtx {
				ctx = ctxWithUser(tc.user)
			}

			res, err := svc.ListCertificates(ctx, tc.filter, 1, 20)
			switch {
			case tc.expectErr != nil:
				require.ErrorIs(t, err, tc.expectErr)
			case tc.expectVal:
				var ve service.ValidationError
				require.ErrorAs(t, err, &ve)
			case tc.expectAny:
				require.Error(t, err)
			default:
				require.NoError(t, err)
				require.Equal(t, tc.repoResult.Total, res.Total)
			}
		})
	}
}

// --- UpdateCertificate ---

func Test_Service_UpdateCertificate(t *testing.T) {
	certID := uuid.New()
	otherCompanyID := uuid.New()
	issued := dateUTC(2026, 1, 1)
	expires := dateUTC(2027, 1, 1)

	cases := []struct {
		name      string
		user      auth.User
		existing  *certificatemodel.Certificate
		getErr    error
		input     certificate.UpdateCertificateInput
		updated   *certificatemodel.Certificate
		updateErr error
		expectErr error
		expectVal bool
		expectAny bool
	}{
		{
			name: "success — seller updates self_declared certificate",
			user: testSellerUser,
			existing: &certificatemodel.Certificate{
				ID:        certID,
				CompanyID: testSellerUser.CompanyID,
				Status:    certificatemodel.StatusSelfDeclared,
				IssuedAt:  issued,
				ExpiresAt: expires,
				IssuedBy:  "Old Org",
			},
			input:   certificate.UpdateCertificateInput{IssuedBy: strPtr("New Org")},
			updated: &certificatemodel.Certificate{ID: certID, CompanyID: testSellerUser.CompanyID, IssuedBy: "New Org", IssuedAt: issued, ExpiresAt: expires},
		},
		{
			name: "forbidden — seller from another company",
			user: testSellerUser,
			existing: &certificatemodel.Certificate{
				ID:        certID,
				CompanyID: otherCompanyID,
				Status:    certificatemodel.StatusSelfDeclared,
				IssuedAt:  issued,
				ExpiresAt: expires,
			},
			input:     certificate.UpdateCertificateInput{IssuedBy: strPtr("Hack")},
			expectErr: service.ErrForbidden,
		},
		{
			name: "conflict — verified certificate cannot be modified",
			user: testSellerUser,
			existing: &certificatemodel.Certificate{
				ID:        certID,
				CompanyID: testSellerUser.CompanyID,
				Status:    certificatemodel.StatusVerified,
				IssuedAt:  issued,
				ExpiresAt: expires,
			},
			input:     certificate.UpdateCertificateInput{IssuedBy: strPtr("New Org")},
			expectErr: service.ErrCertificateCannotBeModified,
		},
		{
			name: "validation — new expires_at before existing issued_at",
			user: testSellerUser,
			existing: &certificatemodel.Certificate{
				ID:        certID,
				CompanyID: testSellerUser.CompanyID,
				Status:    certificatemodel.StatusSelfDeclared,
				IssuedAt:  issued,
				ExpiresAt: expires,
			},
			input:     certificate.UpdateCertificateInput{ExpiresAt: timePtr(dateUTC(2025, 12, 31))},
			expectVal: true,
		},
		{
			name:      "nothing to update",
			user:      testSellerUser,
			input:     certificate.UpdateCertificateInput{},
			expectErr: service.ErrNothingToUpdate,
		},
		{
			name:      "not found",
			user:      testSellerUser,
			input:     certificate.UpdateCertificateInput{IssuedBy: strPtr("Org")},
			getErr:    certificatemodel.ErrCertificateNotFound,
			expectErr: service.ErrCertificateNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockRepo := mocks.NewRepository(t)

			if tc.expectErr != service.ErrNothingToUpdate {
				mockRepo.On("GetCertificateByID", mock.Anything, certID).
					Return(tc.existing, tc.getErr).
					Once()
			}

			if tc.getErr == nil && tc.expectErr == nil && !tc.expectVal &&
				tc.existing != nil && auth.CanManageCompanyResource(tc.user, tc.existing.CompanyID) && tc.existing.CanUpdateMetadata() {
				mockRepo.On("UpdateCertificateMetadata", mock.Anything, certID, mock.AnythingOfType("certificate.UpdateCertificateParams")).
					Return(tc.updated, tc.updateErr).
					Once()
			}

			svc := certificate.NewService(mockRepo, registry.NewStubClient())
			res, err := svc.UpdateCertificate(ctxWithUser(tc.user), certID, tc.input)

			switch {
			case tc.expectErr != nil:
				require.ErrorIs(t, err, tc.expectErr)
				require.Nil(t, res)
			case tc.expectVal:
				var ve service.ValidationError
				require.ErrorAs(t, err, &ve)
				require.Nil(t, res)
			case tc.expectAny:
				require.Error(t, err)
				require.Nil(t, res)
			default:
				require.NoError(t, err)
				require.NotNil(t, res)
				require.Equal(t, "New Org", res.IssuedBy)
			}
		})
	}
}

// --- DeleteCertificate ---

func Test_Service_DeleteCertificate(t *testing.T) {
	certID := uuid.New()
	otherCompanyID := uuid.New()

	cases := []struct {
		name      string
		status    certificatemodel.Status
		companyID uuid.UUID
		expectErr error
	}{
		{name: "success — self_declared", status: certificatemodel.StatusSelfDeclared, companyID: testSellerUser.CompanyID},
		{name: "success — rejected", status: certificatemodel.StatusRejected, companyID: testSellerUser.CompanyID},
		{name: "conflict — verified cannot be deleted", status: certificatemodel.StatusVerified, companyID: testSellerUser.CompanyID, expectErr: service.ErrCertificateCannotBeDeleted},
		{name: "conflict — revoked cannot be deleted", status: certificatemodel.StatusRevoked, companyID: testSellerUser.CompanyID, expectErr: service.ErrCertificateCannotBeDeleted},
		{name: "forbidden — another company", status: certificatemodel.StatusSelfDeclared, companyID: otherCompanyID, expectErr: service.ErrForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockRepo := mocks.NewRepository(t)
			mockRepo.On("GetCertificateByID", mock.Anything, certID).
				Return(&certificatemodel.Certificate{ID: certID, CompanyID: tc.companyID, Status: tc.status}, nil).
				Once()

			if tc.expectErr == nil {
				mockRepo.On("DeleteCertificate", mock.Anything, certID).Return(nil).Once()
			}

			svc := certificate.NewService(mockRepo, registry.NewStubClient())
			err := svc.DeleteCertificate(ctxWithUser(testSellerUser), certID)

			if tc.expectErr != nil {
				require.ErrorIs(t, err, tc.expectErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// --- VerifyCertificate ---

func Test_Service_VerifyCertificate(t *testing.T) {
	certID := uuid.New()
	issued := dateUTC(2026, 1, 1)
	expires := dateUTC(2027, 1, 1)

	makeCert := func(status certificatemodel.Status, number string) *certificatemodel.Certificate {
		return &certificatemodel.Certificate{
			ID:                certID,
			CompanyID:         testSellerUser.CompanyID,
			CertificateType:   "quality",
			CertificateNumber: number,
			IssuedAt:          issued,
			ExpiresAt:         expires,
			Status:            status,
			Source:            certificatemodel.SourceSelfDeclared,
		}
	}

	t.Run("success — manual verify", func(t *testing.T) {
		mockRepo := mocks.NewRepository(t)
		existing := makeCert(certificatemodel.StatusSelfDeclared, "EAC-1")
		mockRepo.On("GetCertificateByID", mock.Anything, certID).Return(existing, nil).Once()
		mockRepo.On("WithTransaction", mock.Anything, mock.AnythingOfType("func(context.Context) error")).
			Return(func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }).
			Once()
		mockRepo.On("UpdateCertificateVerification", mock.Anything, certID, mock.MatchedBy(func(p certificate.UpdateVerificationParams) bool {
			return p.Status == certificatemodel.StatusVerified && p.VerifiedBy != nil && *p.VerifiedBy == testAdminUser.ID
		})).Return(makeCert(certificatemodel.StatusVerified, "EAC-1"), nil).Once()
		mockRepo.On("CreateVerification", mock.Anything, mock.MatchedBy(func(v certificatemodel.Verification) bool {
			return v.Method == certificatemodel.VerificationMethodManual && v.Result == certificatemodel.VerificationResultVerified
		})).Return(&certificatemodel.Verification{ID: uuid.New()}, nil).Once()

		svc := certificate.NewService(mockRepo, registry.NewStubClient())
		res, err := svc.VerifyCertificate(ctxWithUser(testAdminUser), certID, certificate.VerifyCertificateInput{
			Method:  certificatemodel.VerificationMethodManual,
			Result:  certificatemodel.VerificationResultVerified,
			Details: strPtr("Looks good"),
		})
		require.NoError(t, err)
		require.Equal(t, certificatemodel.StatusVerified, res.Status)
	})

	t.Run("success — registry_lookup REG-* auto-verified", func(t *testing.T) {
		mockRepo := mocks.NewRepository(t)
		existing := makeCert(certificatemodel.StatusSelfDeclared, "REG-2026-777")
		mockRepo.On("GetCertificateByID", mock.Anything, certID).Return(existing, nil).Once()
		mockRepo.On("WithTransaction", mock.Anything, mock.AnythingOfType("func(context.Context) error")).
			Return(func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }).
			Once()
		mockRepo.On("UpdateCertificateVerification", mock.Anything, certID, mock.MatchedBy(func(p certificate.UpdateVerificationParams) bool {
			return p.Status == certificatemodel.StatusVerified && p.Source == certificatemodel.SourceExternalRegistry && p.VerifiedBy == nil
		})).Return(makeCert(certificatemodel.StatusVerified, "REG-2026-777"), nil).Once()
		mockRepo.On("CreateVerification", mock.Anything, mock.MatchedBy(func(v certificatemodel.Verification) bool {
			return v.Method == certificatemodel.VerificationMethodRegistryLookup && v.Result == certificatemodel.VerificationResultVerified && v.LatencyMs != nil
		})).Return(&certificatemodel.Verification{ID: uuid.New()}, nil).Once()

		svc := certificate.NewService(mockRepo, registry.NewStubClient())
		res, err := svc.VerifyCertificate(ctxWithUser(testAdminUser), certID, certificate.VerifyCertificateInput{
			Method: certificatemodel.VerificationMethodRegistryLookup,
		})
		require.NoError(t, err)
		require.Equal(t, certificatemodel.StatusVerified, res.Status)
	})

	t.Run("success — registry_lookup non-REG rejected", func(t *testing.T) {
		mockRepo := mocks.NewRepository(t)
		existing := makeCert(certificatemodel.StatusSelfDeclared, "FAKE-001")
		mockRepo.On("GetCertificateByID", mock.Anything, certID).Return(existing, nil).Once()
		mockRepo.On("WithTransaction", mock.Anything, mock.AnythingOfType("func(context.Context) error")).
			Return(func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }).
			Once()
		mockRepo.On("UpdateCertificateVerification", mock.Anything, certID, mock.MatchedBy(func(p certificate.UpdateVerificationParams) bool {
			return p.Status == certificatemodel.StatusRejected && p.RejectedReason != nil
		})).Return(makeCert(certificatemodel.StatusRejected, "FAKE-001"), nil).Once()
		mockRepo.On("CreateVerification", mock.Anything, mock.AnythingOfType("certificate.Verification")).
			Return(&certificatemodel.Verification{ID: uuid.New()}, nil).Once()

		svc := certificate.NewService(mockRepo, registry.NewStubClient())
		res, err := svc.VerifyCertificate(ctxWithUser(testAdminUser), certID, certificate.VerifyCertificateInput{
			Method: certificatemodel.VerificationMethodRegistryLookup,
		})
		require.NoError(t, err)
		require.Equal(t, certificatemodel.StatusRejected, res.Status)
	})

	t.Run("forbidden — seller cannot verify", func(t *testing.T) {
		mockRepo := mocks.NewRepository(t)
		svc := certificate.NewService(mockRepo, registry.NewStubClient())
		_, err := svc.VerifyCertificate(ctxWithUser(testSellerUser), certID, certificate.VerifyCertificateInput{
			Method: certificatemodel.VerificationMethodManual,
			Result: certificatemodel.VerificationResultVerified,
		})
		require.ErrorIs(t, err, service.ErrForbidden)
	})

	t.Run("validation — manual missing result", func(t *testing.T) {
		mockRepo := mocks.NewRepository(t)
		svc := certificate.NewService(mockRepo, registry.NewStubClient())
		_, err := svc.VerifyCertificate(ctxWithUser(testAdminUser), certID, certificate.VerifyCertificateInput{
			Method: certificatemodel.VerificationMethodManual,
		})
		var ve service.ValidationError
		require.ErrorAs(t, err, &ve)
	})

	t.Run("conflict — already verified", func(t *testing.T) {
		mockRepo := mocks.NewRepository(t)
		mockRepo.On("GetCertificateByID", mock.Anything, certID).
			Return(makeCert(certificatemodel.StatusVerified, "REG-1"), nil).Once()

		svc := certificate.NewService(mockRepo, registry.NewStubClient())
		_, err := svc.VerifyCertificate(ctxWithUser(testAdminUser), certID, certificate.VerifyCertificateInput{
			Method: certificatemodel.VerificationMethodManual,
			Result: certificatemodel.VerificationResultVerified,
		})
		require.ErrorIs(t, err, service.ErrInvalidStatusTransition)
	})
}

// --- RevokeCertificate ---

func Test_Service_RevokeCertificate(t *testing.T) {
	certID := uuid.New()

	t.Run("success — admin revokes verified certificate", func(t *testing.T) {
		mockRepo := mocks.NewRepository(t)
		mockRepo.On("GetCertificateByID", mock.Anything, certID).
			Return(&certificatemodel.Certificate{ID: certID, Status: certificatemodel.StatusVerified}, nil).Once()
		mockRepo.On("RevokeCertificate", mock.Anything, certID, testAdminUser.ID, "regulator_request", mock.AnythingOfType("time.Time")).
			Return(&certificatemodel.Certificate{ID: certID, Status: certificatemodel.StatusRevoked, RevokedReason: strPtr("regulator_request")}, nil).Once()

		svc := certificate.NewService(mockRepo, registry.NewStubClient())
		res, err := svc.RevokeCertificate(ctxWithUser(testAdminUser), certID, "regulator_request")
		require.NoError(t, err)
		require.Equal(t, certificatemodel.StatusRevoked, res.Status)
	})

	t.Run("conflict — revoke self_declared", func(t *testing.T) {
		mockRepo := mocks.NewRepository(t)
		mockRepo.On("GetCertificateByID", mock.Anything, certID).
			Return(&certificatemodel.Certificate{ID: certID, Status: certificatemodel.StatusSelfDeclared}, nil).Once()

		svc := certificate.NewService(mockRepo, registry.NewStubClient())
		_, err := svc.RevokeCertificate(ctxWithUser(testAdminUser), certID, "fraud")
		require.ErrorIs(t, err, service.ErrInvalidStatusTransition)
	})

	t.Run("forbidden — seller cannot revoke", func(t *testing.T) {
		mockRepo := mocks.NewRepository(t)
		svc := certificate.NewService(mockRepo, registry.NewStubClient())
		_, err := svc.RevokeCertificate(ctxWithUser(testSellerUser), certID, "fraud")
		require.ErrorIs(t, err, service.ErrForbidden)
	})
}

// --- gRPC verification helpers ---

func Test_Service_VerifyProductCertificates(t *testing.T) {
	pValid := uuid.New()
	pMissing := uuid.New()
	pExpired := uuid.New()
	pRevoked := uuid.New()

	future := time.Now().UTC().AddDate(1, 0, 0)
	laterFuture := time.Now().UTC().AddDate(2, 0, 0)
	past := time.Now().UTC().AddDate(-1, 0, 0)

	mockRepo := mocks.NewRepository(t)
	mockRepo.On("ListCertificatesByProductIDs", mock.Anything, []uuid.UUID{pValid, pMissing, pExpired, pRevoked}).
		Return(map[uuid.UUID][]certificatemodel.Certificate{
			pValid: {
				{ID: uuid.New(), Status: certificatemodel.StatusVerified, ExpiresAt: future},
				{ID: uuid.New(), Status: certificatemodel.StatusVerified, ExpiresAt: laterFuture},
			},
			pExpired: {
				{ID: uuid.New(), Status: certificatemodel.StatusVerified, ExpiresAt: past},
			},
			pRevoked: {
				{ID: uuid.New(), Status: certificatemodel.StatusRevoked, ExpiresAt: future},
			},
			// pMissing is absent — no certificates linked.
		}, nil).Once()

	svc := certificate.NewService(mockRepo, registry.NewStubClient())
	res, err := svc.VerifyProductCertificates(context.Background(), []uuid.UUID{pValid, pMissing, pExpired, pRevoked})
	require.NoError(t, err)
	require.False(t, res.AllValid)
	require.Len(t, res.Results, 4)

	require.True(t, res.Results[0].HasValidCertificate)
	require.Equal(t, laterFuture.Format("2006-01-02"), res.Results[0].ExpiresAt.Format("2006-01-02"))

	require.False(t, res.Results[1].HasValidCertificate)
	require.Equal(t, "no_certificate", res.Results[1].Reason)

	require.False(t, res.Results[2].HasValidCertificate)
	require.Equal(t, "expired", res.Results[2].Reason)

	require.False(t, res.Results[3].HasValidCertificate)
	require.Equal(t, "revoked", res.Results[3].Reason)
}

func Test_Service_VerifySingleCertificate(t *testing.T) {
	future := time.Now().UTC().AddDate(1, 0, 0)
	past := time.Now().UTC().AddDate(-1, 0, 0)

	cases := []struct {
		name         string
		cert         *certificatemodel.Certificate
		repoErr      error
		expectValid  bool
		expectReason string
	}{
		{
			name:         "valid",
			cert:         &certificatemodel.Certificate{ID: uuid.New(), Status: certificatemodel.StatusVerified, ExpiresAt: future},
			expectValid:  true,
			expectReason: "valid",
		},
		{
			name:         "verified but past expires_at",
			cert:         &certificatemodel.Certificate{ID: uuid.New(), Status: certificatemodel.StatusVerified, ExpiresAt: past},
			expectValid:  false,
			expectReason: "expired",
		},
		{
			name:         "revoked",
			cert:         &certificatemodel.Certificate{ID: uuid.New(), Status: certificatemodel.StatusRevoked, ExpiresAt: future},
			expectValid:  false,
			expectReason: "revoked",
		},
		{
			name:         "self_declared",
			cert:         &certificatemodel.Certificate{ID: uuid.New(), Status: certificatemodel.StatusSelfDeclared, ExpiresAt: future},
			expectValid:  false,
			expectReason: "not_verified",
		},
		{
			name:         "not found",
			repoErr:      certificatemodel.ErrCertificateNotFound,
			expectValid:  false,
			expectReason: "not_found",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			certID := uuid.New()
			mockRepo := mocks.NewRepository(t)
			mockRepo.On("GetCertificateByID", mock.Anything, certID).Return(tc.cert, tc.repoErr).Once()

			svc := certificate.NewService(mockRepo, registry.NewStubClient())
			res, err := svc.VerifySingleCertificate(context.Background(), certID)
			require.NoError(t, err)
			require.Equal(t, tc.expectValid, res.Valid)
			require.Equal(t, tc.expectReason, res.Reason)
		})
	}
}

func intPtr(i int) *int {
	return &i
}

func timePtr(t time.Time) *time.Time {
	return &t
}
