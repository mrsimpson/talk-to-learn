package anthropic

import (
	"context"
	"errors"
	"net/http"

	"github.com/mrsimpson/talk-to-learn/app/session"
)

// WHY: the RED stub — the package compiles and the contract tests fail on behaviour until the
// adapter is built.
const DefaultBaseURL = "https://api.anthropic.com"

type Config struct {
	BaseURL            string
	Model              string
	APIKey             string
	ReasoningEffort    string
	MotherTongue       string
	TargetLanguage     string
	MotherTongueCode   string
	TargetLanguageCode string
}

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{}}
}

func (c *Client) Complete(context.Context, session.LLMRequest) (session.LLMAnswer, error) {
	return session.LLMAnswer{}, errors.New("red stub: not implemented")
}
