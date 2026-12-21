// WHY: bb-llm-anthropic — the second LLM wire protocol. Anthropic's Messages API is not
// OpenAI-shaped, so it is its own adapter behind the same if-llm port the OpenAI-compatible client
// implements; the port is what stays one, not the wire format. Remote, on explicit opt-in.
package anthropic
