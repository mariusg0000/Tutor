// Package tutor embeds the server-owned data trees (lessons, prompts) so the
// static binary carries them without runtime filesystem
// access.
package tutor

import "embed"

//go:embed all:server/lessons
var LessonsFS embed.FS

//go:embed server/prompts/*.md
var PromptsFS embed.FS

//go:embed server/tts_voices.json
var TTSVoices []byte
