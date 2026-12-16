package openai

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// WHY: D7 demands temperature 0, so the field is always marshalled — a plain float64 without
// omitempty sends it even as 0, while an omitted field would fall back to the server's default.
type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

type chatChoice struct {
	Message chatMessage `json:"message"`
}

// WHY: reasoning_content and other vendor fields ride along in the response but are not part of
// this contract, so the decoder never declares them and simply ignores them.
type chatResponse struct {
	Choices []chatChoice `json:"choices"`
}
