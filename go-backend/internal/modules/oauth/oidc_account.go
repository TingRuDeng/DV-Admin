package oauth

import (
	"context"
	"errors"
	"time"
)

type OIDCAccountService struct {
	repo OIDCAccountRepository
	cfg  OIDCConfig
	now  func() time.Time
}

func NewOIDCAccountService(repo OIDCAccountRepository, cfg OIDCConfig) *OIDCAccountService {
	return &OIDCAccountService{repo: repo, cfg: cfg, now: time.Now}
}

func (s *OIDCAccountService) Resolve(
	ctx context.Context,
	profile OIDCProfile,
	issuer string,
) (User, error) {
	identity, err := s.repo.FindOIDCIdentity(ctx, issuer, profile.Subject)
	if err == nil {
		return ensureActiveOIDCUser(identity.User)
	}
	if !errors.Is(err, ErrNotFound) {
		return User{}, err
	}
	var user User
	matched, matchErr := s.matchByEmail(ctx, profile, issuer)
	if matchErr != nil {
		return User{}, matchErr
	}
	if matched == nil {
		if !s.cfg.AutoProvision || !emailDomainAllowed(profile, s.cfg.AllowedEmailDomains) {
			return User{}, &OidcError{Message: MessageNotProvisioned}
		}
		linked, linkErr := s.repo.CreateOrLinkOIDCIdentity(ctx, issuer, profile, nil)
		if linkErr != nil {
			return User{}, linkErr
		}
		user = linked
	} else {
		existingID := matched.ID
		linked, linkErr := s.repo.CreateOrLinkOIDCIdentity(ctx, issuer, profile, &existingID)
		if linkErr != nil {
			return User{}, linkErr
		}
		user = linked
	}
	return ensureActiveOIDCUser(user)
}

func ensureActiveOIDCUser(user User) (User, error) {
	if user.IsActive == 0 {
		return User{}, &OidcError{Message: MessageUserDisabled}
	}
	return user, nil
}

func (s *OIDCAccountService) matchByEmail(
	ctx context.Context,
	profile OIDCProfile,
	issuer string,
) (*User, error) {
	if !s.cfg.MatchExistingByEmail || !profile.EmailVerified {
		return nil, nil
	}
	matches, err := s.repo.ListNonSuperUsersByEmail(ctx, profile.Email)
	if err != nil {
		return nil, err
	}
	if len(matches) > 1 {
		return nil, &OidcError{Message: MessageEmailAmbiguous}
	}
	if len(matches) == 0 {
		return nil, nil
	}
	hasIdentity, err := s.repo.HasOIDCIdentityForIssuerAndUser(ctx, issuer, matches[0].ID)
	if err != nil {
		return nil, err
	}
	if hasIdentity {
		return nil, &OidcError{Message: MessageNotProvisioned}
	}
	matched := matches[0]
	return &matched, nil
}

func (s *OIDCAccountService) RecordLogin(
	ctx context.Context,
	user User,
	issuer, subject string,
) error {
	return s.repo.RecordOIDCLogin(ctx, issuer, subject, user.ID, s.now().UTC())
}
