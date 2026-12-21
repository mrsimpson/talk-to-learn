package anthropic

// WHY: blank imports satisfy the building block's declared requires until real code uses the
// interfaces; delete each import when it is used.
import (
	_ "github.com/mrsimpson/talk-to-learn/app/llmtutor/shared"
	_ "github.com/mrsimpson/talk-to-learn/app/session"
)
