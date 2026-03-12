package handlers

import (
	"strconv"
	"strings"

	"github.com/go-telegram/bot/models"
)

const (
	MaskPrefixLength = 4
	MaskSuffixLength = 4
)

const (
	commandArgParts = 2
	maskPlaceholder = "***"
	apiKeyCommand   = "/apikey"
	modelCommand    = "/model"
)

const (
	apiKeyPrefix        = "nexos-"
	ModelCallbackPrefix = "setmodel:"
)

//nolint:gosec // These are UI button labels, not credentials.
const (
	MenuButtonHelp       = "Help"
	MenuButtonSetAPIKey  = "Set API Key"
	MenuButtonGetAPIKey  = "Get API Key"
	MenuButtonSetModel   = "Set model"
	MenuButtonGetModel   = "Show current model"
	MenuButtonListModels = "List all available models"
	MenuButtonClear      = "Clear context"
)

func ValidateAPIKey(key string) bool {
	return len(key) > len(apiKeyPrefix) && strings.HasPrefix(key, apiKeyPrefix)
}

func MaskAPIKey(key string) string {
	switch {
	case len(key) >= MaskPrefixLength+MaskSuffixLength:
		return key[:MaskPrefixLength] + strings.Repeat("*", len(key)-MaskPrefixLength-MaskSuffixLength) +
			key[len(key)-MaskSuffixLength:]
	default:
		prefix := key
		if len(prefix) > MaskPrefixLength {
			prefix = prefix[:MaskPrefixLength]
		}
		suffix := key
		if len(suffix) > MaskSuffixLength {
			suffix = suffix[len(suffix)-MaskSuffixLength:]
		}
		return prefix + maskPlaceholder + suffix
	}
}

func parseCommandArgument(message, command string) (string, bool) {
	parts := strings.SplitN(strings.TrimSpace(message), " ", commandArgParts)
	if len(parts) < commandArgParts || !strings.HasPrefix(parts[0], command) {
		return "", true
	}

	argument := strings.TrimSpace(parts[1])
	return argument, argument == ""
}

func ParseAPIKeyFromMessage(message string) (string, bool) {
	return parseCommandArgument(message, apiKeyCommand)
}

func ParseModelFromMessage(message string) (string, bool) {
	return parseCommandArgument(message, modelCommand)
}

func FormatGetModelResponse(model string) string {
	if model == "" {
		return MsgModelNotSet
	}
	return MsgModelCurrent + model
}

func FormatGetAPIKeyResponse(apiKey string) string {
	if apiKey == "" {
		return "You haven't set an API key yet. Use /apikey <your_key> to set one."
	}
	return "Your API key is set: " + MaskAPIKey(apiKey)
}

func commandKeyboard() *models.ReplyKeyboardMarkup {
	return &models.ReplyKeyboardMarkup{
		Keyboard: [][]models.KeyboardButton{
			{
				{Text: MenuButtonHelp},
			},
			{
				{Text: MenuButtonSetAPIKey},
				{Text: MenuButtonGetAPIKey},
			},
			{
				{Text: MenuButtonSetModel},
				{Text: MenuButtonGetModel},
				{Text: MenuButtonListModels},
			},
		},
		IsPersistent:          true,
		ResizeKeyboard:        true,
		InputFieldPlaceholder: "Choose an action",
	}
}

func modelCallbackData(index int) string {
	return ModelCallbackPrefix + strconv.Itoa(index)
}

func parseModelCallbackIndex(data string) (int, bool) {
	if !strings.HasPrefix(data, ModelCallbackPrefix) {
		return 0, false
	}

	index, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(data, ModelCallbackPrefix)))
	if err != nil || index < 0 {
		return 0, false
	}

	return index, true
}

func modelListKeyboard(modelList []string) *models.InlineKeyboardMarkup {
	if len(modelList) == 0 {
		return nil
	}

	keyboard := make([][]models.InlineKeyboardButton, 0, len(modelList))
	for i, model := range modelList {
		keyboard = append(keyboard, []models.InlineKeyboardButton{{
			Text:         model,
			CallbackData: modelCallbackData(i),
		}})
	}

	return &models.InlineKeyboardMarkup{InlineKeyboard: keyboard}
}

//nolint:gosec // These are user-facing message strings, not credentials
const (
	MsgWelcome           = "Welcome! I'm your Nexos.ai API key management bot. Use /help to see available commands."
	MsgHelp              = "Available commands:\n/start - Start the bot\n/help - Show this help message\n/apikey <your_key> - Set your Nexos.ai API key\n/getapikey - Check if your API key is set\n/model <model_name> - Set the AI model to use\n/getmodel - Show your current model\n/listmodels - List available models\n/clear - Clear conversation history\n\nYou can also just type a message to chat with the AI."
	MsgAPIKeySaved       = "✅ Your Nexos.ai API key has been saved securely."
	MsgAPIKeyMissingArg  = "Please provide an API key. Usage: /apikey <your_api_key>"
	MsgAPIKeySaveError   = "❌ Failed to save API key. Please try again later."
	MsgAPIKeyGetError    = "❌ Failed to retrieve API key. Please try again later."
	MsgChatNoAPIKey      = "Please set your Nexos.ai API key first using /apikey <your_key>"
	MsgChatNotConfigured = "Chat feature is not configured. Please contact the bot administrator."
	MsgChatStreaming     = "Thinking…"
	MsgChatAPIError      = "❌ Failed to get response from Nexos.ai. Please try again later."
	MsgChatEmptyResponse = "I didn't receive a response. Please try again."
	MsgModelSaved        = "✅ Your model has been set to: "
	MsgModelSelected     = "Model selected: "
	MsgModelMissingArg   = "Please provide a model name. Usage: /model <model_name>"
	MsgModelSaveError    = "❌ Failed to save model. Please try again later."
	MsgModelGetError     = "❌ Failed to retrieve model. Please try again later."
	MsgModelNotSet       = "You haven't set a model yet. Use /model <model_name> to set one."
	MsgModelCurrent      = "Your current model is: "
	MsgAPIKeyInvalid     = "Invalid API key format. Keys must start with \"nexos-\". Usage: /apikey nexos-your_key"
	MsgCleared           = "Conversation history cleared."
	MsgClearError        = "❌ Failed to clear conversation history. Please try again later."
	MsgModelsLoading     = "Fetching available models..."
	MsgModelsError       = "❌ Failed to fetch models. Please try again later."
	MsgModelsPrompt      = "Choose a model:"
	MsgModelsEmpty       = "No models available."
	MsgModelsExpired     = "This model list has expired. Please use /listmodels to get a fresh list."
)
