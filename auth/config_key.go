package auth

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gosoline-project/httpserver"
	"github.com/justtrackio/gosoline/pkg/cfg"
	"github.com/justtrackio/gosoline/pkg/funk"
	"github.com/justtrackio/gosoline/pkg/log"
)

const (
	ByAnonymous     = "anonymous"
	ByApiKey        = "apiKey"
	HeaderApiKey    = "X-API-KEY"
	AttributeApiKey = "apiKey"
)

type configKeyAuthenticator struct {
	logger   log.Logger
	keys     []string
	provider ApiKeyProvider
}

type ApiKeyProvider func(ginCtx *gin.Context) string

func ConfigKeyHandlerFactory(provider ApiKeyProvider) httpserver.MiddlewareFactory {
	return func(ctx context.Context, config cfg.Config, logger log.Logger, settings *httpserver.Settings) (gin.HandlerFunc, error) {
		return NewConfigKeyHandler(config, logger, settings.Name, provider)
	}
}

func NewConfigKeyHandler(config cfg.Config, logger log.Logger, name string, provider ApiKeyProvider) (gin.HandlerFunc, error) {
	var err error
	var auth Authenticator

	if auth, err = NewConfigKeyAuthenticator(config, logger, name, provider); err != nil {
		return nil, fmt.Errorf("could not create config key authenticator: %w", err)
	}

	return func(ginCtx *gin.Context) {
		valid, err := auth.IsValid(ginCtx)

		if valid {
			return
		}

		if err == nil {
			err = fmt.Errorf("the api key wasn't valid nor was there an error")
		}

		ginCtx.JSON(http.StatusUnauthorized, gin.H{errorResponseKey: err.Error()})
		ginCtx.Abort()
	}, nil
}

func NewConfigKeyAuthenticator(config cfg.Config, logger log.Logger, name string, provider ApiKeyProvider) (Authenticator, error) {
	var err error
	var keys []string

	if keys, err = config.GetStringSlice(fmt.Sprintf("%s.keys", configAuthKey(name))); err != nil {
		return nil, fmt.Errorf("could not get string slice from config: %w", err)
	}

	keys = funk.Filter(keys, func(key string) bool {
		return key != ""
	})

	return NewConfigKeyAuthenticatorWithInterfaces(logger, keys, provider), nil
}

func NewConfigKeyAuthenticatorWithInterfaces(logger log.Logger, keys []string, provider ApiKeyProvider) Authenticator {
	return &configKeyAuthenticator{
		logger:   logger,
		keys:     keys,
		provider: provider,
	}
}

func (a *configKeyAuthenticator) IsValid(ginCtx *gin.Context) (bool, error) {
	apiKey := a.provider(ginCtx)

	if apiKey == "" {
		return false, fmt.Errorf("no api key provided")
	}

	if len(a.keys) == 0 {
		return false, fmt.Errorf("there are no api keys configured")
	}

	matched := false
	for _, k := range a.keys {
		if subtle.ConstantTimeCompare([]byte(k), []byte(apiKey)) == 1 {
			matched = true
		}
	}
	if !matched {
		return false, fmt.Errorf("api key does not match")
	}

	user := &Subject{
		Name:            Anonymous,
		Anonymous:       true,
		AuthenticatedBy: ByApiKey,
		Attributes: map[string]any{
			AttributeApiKey: apiKey,
		},
	}

	RequestWithSubject(ginCtx, user)

	return true, nil
}

func ProvideValueFromQueryParam(queryParam string) ApiKeyProvider {
	return func(ginCtx *gin.Context) string {
		return ginCtx.Query(queryParam)
	}
}

func ProvideValueFromHeader(header string) ApiKeyProvider {
	return func(ginCtx *gin.Context) string {
		return ginCtx.GetHeader(header)
	}
}

func ProvideValueFromUriPath(param string) ApiKeyProvider {
	return func(ginCtx *gin.Context) string {
		return ginCtx.Param(param)
	}
}
