package main

import (
	"testing"

	"telegram-bot/handlers"
)

func TestIntegration(t *testing.T) {
	if handlers.MaskPrefixLength != 4 {
		t.Errorf("MaskPrefixLength = %d, want 4", handlers.MaskPrefixLength)
	}
	if handlers.MaskSuffixLength != 4 {
		t.Errorf("MaskSuffixLength = %d, want 4", handlers.MaskSuffixLength)
	}

	_ = []string{
		handlers.MsgWelcome,
		handlers.MsgHelp,
		handlers.MsgAPIKeySaved,
		handlers.MsgAPIKeyMissingArg,
		handlers.MsgAPIKeySaveError,
		handlers.MsgAPIKeyGetError,
	}
}
