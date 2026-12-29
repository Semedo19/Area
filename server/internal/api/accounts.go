package api

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"golang.org/x/text/language"

	"area/server/internal/auth"
	"area/server/internal/generated/publicapi"
)

// Operations of the local accounts, of their confirmation (ADR 0030) and of
// the sessions (ADR 0008).

func (s *Server) Register(ctx context.Context, request publicapi.RegisterRequestObject) (publicapi.RegisterResponseObject, error) {
	_, err := s.accounts.Register(ctx, request.Body.Email, request.Body.Password, mailLanguage(request.Params.AcceptLanguage))
	var invalid *auth.ValidationError
	switch {
	case errors.As(err, &invalid):
		failed, err := validationFailed(invalid)
		if err != nil {
			return nil, err
		}
		return publicapi.Register422JSONResponse{ValidationFailedJSONResponse: failed}, nil
	case errors.Is(err, auth.ErrEmailTaken):
		return publicapi.Register409JSONResponse{ConflictJSONResponse: publicapi.ConflictJSONResponse{
			Code:    publicapi.ApiErrorCodeEmailAlreadyRegistered,
			Message: "email already registered",
		}}, nil
	case err != nil:
		return nil, err
	}
	return publicapi.Register201Response{}, nil
}

func (s *Server) ConfirmAccount(ctx context.Context, request publicapi.ConfirmAccountRequestObject) (publicapi.ConfirmAccountResponseObject, error) {
	err := s.accounts.ConfirmAccount(ctx, request.Body.Token, request.Body.Password)
	if errors.Is(err, auth.ErrInvalidConfirmation) {
		return publicapi.ConfirmAccount400JSONResponse{BadRequestJSONResponse: publicapi.BadRequestJSONResponse{
			Code:    publicapi.ApiErrorCodeInvalidConfirmationToken,
			Message: "confirmation link unknown, expired or already used",
		}}, nil
	}
	if errors.Is(err, auth.ErrInvalidCredentials) {
		return publicapi.ConfirmAccount401JSONResponse(invalidCredentials), nil
	}
	if err != nil {
		return nil, err
	}
	return publicapi.ConfirmAccount204Response{}, nil
}

// ResendConfirmation always answers 204: it never tells whether the address
// has an account.
func (s *Server) ResendConfirmation(_ context.Context, request publicapi.ResendConfirmationRequestObject) (publicapi.ResendConfirmationResponseObject, error) {
	s.accounts.ResendConfirmation(request.Body.Email, mailLanguage(request.Params.AcceptLanguage))
	return publicapi.ResendConfirmation204Response{}, nil
}

// mailLanguages are the languages of the e-mails, matched against the header
// Accept-Language. The first one is the default.
var (
	mailLanguages       = []auth.Language{auth.French, auth.English}
	mailLanguageMatcher = language.NewMatcher([]language.Tag{language.French, language.English})
)

// mailLanguage is the language that the client prefers, French when it asks
// for none that we write, or when its header is unreadable.
func mailLanguage(acceptLanguage *string) auth.Language {
	if acceptLanguage == nil {
		return mailLanguages[0]
	}
	// Without any tag, the matcher returns the first language.
	tags, _, err := language.ParseAcceptLanguage(*acceptLanguage)
	if err != nil {
		return mailLanguages[0]
	}
	_, index, _ := mailLanguageMatcher.Match(tags...)
	return mailLanguages[index]
}

// CreateSession logs the browser in. A session it already held is ended: its
// cookie is replaced, so the client could not end it any more. The mobile
// client keeps its token itself, and ends its session with DeleteSession.
func (s *Server) CreateSession(ctx context.Context, request publicapi.CreateSessionRequestObject) (publicapi.CreateSessionResponseObject, error) {
	token, err := s.accounts.Relogin(ctx, request.Body.Email, request.Body.Password, previousToken(ctx))
	if errors.Is(err, auth.ErrInvalidCredentials) {
		return publicapi.CreateSession401JSONResponse(invalidCredentials), nil
	}
	if errors.Is(err, auth.ErrNotConfirmed) {
		return publicapi.CreateSession403JSONResponse(accountNotConfirmed), nil
	}
	if err != nil {
		return nil, err
	}
	cookie := sessionCookieHeader(token)
	return publicapi.CreateSession204Response{
		Headers: publicapi.CreateSession204ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (s *Server) CreateToken(ctx context.Context, request publicapi.CreateTokenRequestObject) (publicapi.CreateTokenResponseObject, error) {
	token, err := s.accounts.Login(ctx, request.Body.Email, request.Body.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		return publicapi.CreateToken401JSONResponse(invalidCredentials), nil
	}
	if errors.Is(err, auth.ErrNotConfirmed) {
		return publicapi.CreateToken403JSONResponse(accountNotConfirmed), nil
	}
	if err != nil {
		return nil, err
	}
	return publicapi.CreateToken200JSONResponse{Token: token}, nil
}

func (s *Server) DeleteSession(ctx context.Context, _ publicapi.DeleteSessionRequestObject) (publicapi.DeleteSessionResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.accounts.Logout(ctx, session.Session); err != nil {
		return nil, err
	}
	var response publicapi.DeleteSession204Response
	if session.viaCookie {
		cleared := clearedSessionCookieHeader()
		response.Headers.SetCookie = &cleared
	}
	return response, nil
}

func (s *Server) GetMe(ctx context.Context, _ publicapi.GetMeRequestObject) (publicapi.GetMeResponseObject, error) {
	session, err := sessionFrom(ctx)
	if err != nil {
		return nil, err
	}
	account := session.Account
	linked, err := s.identityLinked(ctx, account)
	if err != nil {
		return nil, err
	}
	return publicapi.GetMe200JSONResponse{
		Id:             account.ID,
		Email:          openapi_types.Email(account.Email),
		CreatedAt:      account.CreatedAt.UTC(),
		IdentityLinked: linked,
	}, nil
}

// invalidCredentials answers a wrong address or password, without telling
// which one.
var invalidCredentials = publicapi.ApiError{
	Code:    publicapi.ApiErrorCodeInvalidCredentials,
	Message: "invalid email or password",
}

// accountNotConfirmed answers the right password of an account whose
// confirmation link was never opened.
var accountNotConfirmed = publicapi.ApiError{
	Code:    publicapi.ApiErrorCodeAccountNotConfirmed,
	Message: "account not confirmed",
}

// validationFailed turns the broken rules of a registration into the 422
// answer of the contract: one error per field, with its code and arguments.
func validationFailed(invalid *auth.ValidationError) (publicapi.ValidationFailedJSONResponse, error) {
	errs := make([]publicapi.ValidationError, 0, len(invalid.Violations))
	for _, violation := range invalid.Violations {
		code, args, err := validationCode(violation.Rule)
		if err != nil {
			return publicapi.ValidationFailedJSONResponse{}, err
		}
		errs = append(errs, publicapi.ValidationError{Code: code, Path: violation.Field, Args: args})
	}
	return publicapi.ValidationFailedJSONResponse{Errors: errs}, nil
}

func validationCode(rule auth.Rule) (publicapi.ValidationErrorCode, *map[string]string, error) {
	switch rule {
	case auth.RuleInvalidEmail:
		return publicapi.ValidationErrorCodeInvalidEmail, nil, nil
	case auth.RulePasswordTooShort:
		return publicapi.ValidationErrorCodePasswordTooShort, &map[string]string{"min": strconv.Itoa(auth.MinPasswordLength)}, nil
	case auth.RulePasswordTooLong:
		return publicapi.ValidationErrorCodePasswordTooLong, &map[string]string{"max": strconv.Itoa(auth.MaxPasswordLength)}, nil
	default:
		return "", nil, fmt.Errorf("no validation code for rule %d", rule)
	}
}
