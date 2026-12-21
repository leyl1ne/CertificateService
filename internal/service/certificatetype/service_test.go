package certificatetype_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/leyl1ne/CertificateService/internal/model/auth"
	certificatetypemodel "github.com/leyl1ne/CertificateService/internal/model/certificatetype"
	"github.com/leyl1ne/CertificateService/internal/service"
	"github.com/leyl1ne/CertificateService/internal/service/certificatetype"
	"github.com/leyl1ne/CertificateService/internal/service/certificatetype/mocks"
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
)

func ctxWithUser(u auth.User) context.Context {
	return auth.ContextWithUser(context.Background(), u)
}

func Test_Service_ListCertificateTypes(t *testing.T) {
	now := time.Now().UTC()

	cases := []struct {
		name      string
		types     []certificatetypemodel.CertificateType
		repoErr   error
		expectErr bool
	}{
		{
			name: "success — returns types",
			types: []certificatetypemodel.CertificateType{
				{ID: uuid.New(), Code: "quality", Name: "Quality Certificate", IsActive: true, CreatedAt: now},
				{ID: uuid.New(), Code: "organic", Name: "Organic Certificate", IsActive: true, CreatedAt: now},
			},
		},
		{
			name:  "success — empty list",
			types: []certificatetypemodel.CertificateType{},
		},
		{
			name:      "repo error",
			repoErr:   errors.New("db connection lost"),
			expectErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockRepo := mocks.NewRepository(t)
			mockRepo.On("ListCertificateTypes", mock.Anything).
				Return(tc.types, tc.repoErr).
				Once()

			svc := certificatetype.NewService(mockRepo)
			result, err := svc.ListCertificateTypes(context.Background())

			if tc.expectErr {
				require.Error(t, err)
				require.Nil(t, result)
			} else {
				require.NoError(t, err)
				require.Len(t, result, len(tc.types))
			}
		})
	}
}

func Test_Service_CreateCertificateType(t *testing.T) {
	desc := "Food safety declaration"

	type mockSetup struct {
		userInCtx bool
		user      auth.User
		created   *certificatetypemodel.CertificateType
		createErr error
	}

	cases := []struct {
		name      string
		input     certificatetype.CreateCertificateTypeInput
		mockSetup mockSetup
		expectErr error
		expectAny bool
	}{
		{
			name: "success — admin creates type",
			input: certificatetype.CreateCertificateTypeInput{
				Code:        "quality",
				Name:        "Quality Certificate",
				Description: &desc,
			},
			mockSetup: mockSetup{
				userInCtx: true,
				user:      testAdminUser,
				created: &certificatetypemodel.CertificateType{
					ID:          uuid.New(),
					Code:        "quality",
					Name:        "Quality Certificate",
					Description: &desc,
					IsActive:    true,
					CreatedAt:   time.Now().UTC(),
				},
			},
		},
		{
			name: "forbidden — seller cannot create type",
			input: certificatetype.CreateCertificateTypeInput{
				Code: "quality",
				Name: "Quality",
			},
			mockSetup: mockSetup{
				userInCtx: true,
				user:      testSellerUser,
			},
			expectErr: service.ErrForbidden,
		},
		{
			name: "forbidden — no user in context",
			input: certificatetype.CreateCertificateTypeInput{
				Code: "quality",
				Name: "Quality",
			},
			mockSetup: mockSetup{
				userInCtx: false,
			},
			expectErr: service.ErrForbidden,
		},
		{
			name: "conflict — duplicate code",
			input: certificatetype.CreateCertificateTypeInput{
				Code: "quality",
				Name: "Quality",
			},
			mockSetup: mockSetup{
				userInCtx: true,
				user:      testAdminUser,
				createErr: certificatetypemodel.ErrTypeAlreadyExists,
			},
			expectErr: service.ErrCertificateTypeAlreadyExists,
		},
		{
			name: "unexpected repo error",
			input: certificatetype.CreateCertificateTypeInput{
				Code: "quality",
				Name: "Quality",
			},
			mockSetup: mockSetup{
				userInCtx: true,
				user:      testAdminUser,
				createErr: errors.New("db connection lost"),
			},
			expectAny: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockRepo := mocks.NewRepository(t)

			if tc.mockSetup.userInCtx && auth.CanManageCertificateTypes(tc.mockSetup.user) {
				mockRepo.On("CreateCertificateType", mock.Anything, mock.AnythingOfType("certificatetype.CertificateType")).
					Return(tc.mockSetup.created, tc.mockSetup.createErr).
					Once()
			}

			svc := certificatetype.NewService(mockRepo)

			ctx := context.Background()
			if tc.mockSetup.userInCtx {
				ctx = ctxWithUser(tc.mockSetup.user)
			}

			result, err := svc.CreateCertificateType(ctx, tc.input)

			switch {
			case tc.expectErr != nil:
				require.ErrorIs(t, err, tc.expectErr)
				require.Nil(t, result)
			case tc.expectAny:
				require.Error(t, err)
				require.Nil(t, result)
			default:
				require.NoError(t, err)
				require.NotNil(t, result)
				require.Equal(t, tc.mockSetup.created.ID, result.ID)
				require.Equal(t, tc.input.Code, result.Code)
				require.True(t, result.IsActive)
			}
		})
	}
}
