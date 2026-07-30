package backend

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

func TestRpaDesignerRandomGeneratorOutputsWordAndVariable(t *testing.T) {
	app := &App{}
	output, err := app.rpaDesignerRunRandomGenerator(context.Background(), map[string]any{
		"generatorType":    "random-words",
		"capitalizeWords":  true,
		"includeNumbers":   true,
		"wordNumberLength": 4,
		"variableName":     "signupName",
	}, nil)
	if err != nil {
		t.Fatalf("generate random word: %v", err)
	}
	value := stringFromAny(output["value"])
	if !regexp.MustCompile(`^[A-Z][a-z]+[0-9]{4}$`).MatchString(value) {
		t.Fatalf("unexpected random word: %q", value)
	}
	if output["variable:signupName"] != value || output["variable:generatedValue"] != value {
		t.Fatalf("generator variables were not exported: %#v", output)
	}
}

func TestRpaDesignerRandomGeneratorOutputsPasswordPhrase(t *testing.T) {
	app := &App{}
	output, err := app.rpaDesignerRunRandomGenerator(context.Background(), map[string]any{
		"generatorType":   "password-phrase",
		"wordCount":       5,
		"wordSeparator":   "_",
		"capitalizeWords": true,
		"includeNumbers":  false,
	}, nil)
	if err != nil {
		t.Fatalf("generate password phrase: %v", err)
	}
	value := stringFromAny(output["value"])
	parts := strings.Split(value, "_")
	if len(parts) != 5 {
		t.Fatalf("expected five phrase words, got %q", value)
	}
	for _, part := range parts {
		if part == "" || part[0] < 'A' || part[0] > 'Z' {
			t.Fatalf("expected capitalized phrase word, got %q", part)
		}
	}
	if output["variable:generatedPhrase"] != value {
		t.Fatalf("password phrase variable was not exported: %#v", output)
	}
}

func TestRpaDesignerRandomGeneratorPasswordHonorsCharacterRules(t *testing.T) {
	app := &App{}
	output, err := app.rpaDesignerRunRandomGenerator(context.Background(), map[string]any{
		"generatorType":     "password",
		"length":            32,
		"includeUppercase":  true,
		"includeLowercase":  true,
		"includeDigits":     true,
		"includeSpecial":    true,
		"specialCharacters": "!@",
		"minDigits":         2,
		"minSpecial":        1,
		"avoidAmbiguous":    true,
	}, nil)
	if err != nil {
		t.Fatalf("generate password: %v", err)
	}
	value := stringFromAny(output["value"])
	if len([]rune(value)) != 32 || !regexp.MustCompile(`[A-Z]`).MatchString(value) || !regexp.MustCompile(`[a-z]`).MatchString(value) || !regexp.MustCompile(`[2-9]`).MatchString(value) || !regexp.MustCompile(`[!@]`).MatchString(value) {
		t.Fatalf("password did not honor character rules: %q", value)
	}
	if strings.ContainsAny(value, "Il1O0o") {
		t.Fatalf("password contains an ambiguous character: %q", value)
	}
	if output["variable:generatedPassword"] != value {
		t.Fatalf("password variable was not exported: %#v", output)
	}
}
