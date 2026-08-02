package backend

import (
	"context"
	"regexp"
	"strconv"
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

func TestRpaDesignerRandomGeneratorOutputsMultipleIndependentVariables(t *testing.T) {
	app := &App{}
	output, err := app.rpaDesignerRunRandomGenerator(context.Background(), map[string]any{
		"outputs": []map[string]any{
			{"variableName": "accountName", "generatorType": "random-words", "capitalizeWords": true, "includeNumbers": false},
			{"variableName": "passphrase", "generatorType": "password-phrase", "wordCount": 4, "wordSeparator": "_"},
			{"variableName": "password", "generatorType": "password", "length": 24, "includeUppercase": true, "includeLowercase": true, "includeDigits": true, "includeSpecial": false, "minDigits": 2},
		},
	}, nil)
	if err != nil {
		t.Fatalf("generate multiple random outputs: %v", err)
	}
	if count := intFromAny(output["count"]); count != 3 {
		t.Fatalf("expected three generated outputs, got %d", count)
	}
	for _, name := range []string{"accountName", "passphrase", "password"} {
		value := stringFromAny(output["variable:"+name])
		if value == "" {
			t.Fatalf("expected generated value for %s, got %#v", name, output)
		}
	}
	if len(strings.Split(stringFromAny(output["variable:passphrase"]), "_")) != 4 {
		t.Fatalf("password phrase rule was not applied: %#v", output["variable:passphrase"])
	}
	if len([]rune(stringFromAny(output["variable:password"]))) != 24 {
		t.Fatalf("password length rule was not applied: %#v", output["variable:password"])
	}
}

func TestRpaDesignerRandomGeneratorAdditionalContentSupportsPrefixAndSuffix(t *testing.T) {
	cases := []struct {
		name   string
		config map[string]any
		prefix string
		suffix string
	}{
		{
			name: "random word suffix",
			config: map[string]any{
				"generatorType":             "random-words",
				"includeNumbers":            false,
				"additionalContent":         "xxx",
				"additionalContentPosition": "suffix",
			},
			suffix: "xxx",
		},
		{
			name: "password phrase prefix",
			config: map[string]any{
				"generatorType":             "password-phrase",
				"wordCount":                 3,
				"additionalContent":         "pre-",
				"additionalContentPosition": "prefix",
			},
			prefix: "pre-",
		},
		{
			name: "password suffix",
			config: map[string]any{
				"generatorType":             "password",
				"length":                    12,
				"includeUppercase":          true,
				"includeLowercase":          true,
				"includeDigits":             true,
				"includeSpecial":            false,
				"additionalContent":         "-fixed",
				"additionalContentPosition": "suffix",
			},
			suffix: "-fixed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, value, err := rpaDesignerGenerateRandomGeneratorValue(tc.config)
			if err != nil {
				t.Fatalf("generate value: %v", err)
			}
			if tc.prefix != "" && !strings.HasPrefix(value, tc.prefix) {
				t.Fatalf("expected prefix %q, got %q", tc.prefix, value)
			}
			if tc.suffix != "" && !strings.HasSuffix(value, tc.suffix) {
				t.Fatalf("expected suffix %q, got %q", tc.suffix, value)
			}
		})
	}
}

func TestRpaDesignerRandomGeneratorDateHonorsRangeOrderAndSeparator(t *testing.T) {
	_, value, err := rpaDesignerGenerateRandomGeneratorValue(map[string]any{
		"generatorType":             "random-date",
		"dateStart":                 "2024-02-01",
		"dateEnd":                   "2024-02-03",
		"dateOrder":                 "dmy",
		"dateSeparator":             "/",
		"additionalContent":         "-fixed",
		"additionalContentPosition": "suffix",
	})
	if err != nil {
		t.Fatalf("generate random date: %v", err)
	}
	if !regexp.MustCompile(`^(01|02|03)/02/2024-fixed$`).MatchString(value) {
		t.Fatalf("unexpected random date: %q", value)
	}
}

func TestRpaDesignerRandomGeneratorNumberHonorsRangeAndDecimals(t *testing.T) {
	_, value, err := rpaDesignerGenerateRandomGeneratorValue(map[string]any{
		"generatorType":  "random-number",
		"numberMin":      -2.5,
		"numberMax":      4.5,
		"numberDecimals": 2,
	})
	if err != nil {
		t.Fatalf("generate random number: %v", err)
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || parsed < -2.5 || parsed > 4.5 {
		t.Fatalf("random number is outside range: %q", value)
	}
	if !regexp.MustCompile(`^-?[0-9]+\.[0-9]{2}$`).MatchString(value) {
		t.Fatalf("expected two decimal places, got %q", value)
	}
}

func TestRpaDesignerRandomGeneratorRejectsDuplicateOutputVariables(t *testing.T) {
	app := &App{}
	_, err := app.rpaDesignerRunRandomGenerator(context.Background(), map[string]any{
		"outputs": []map[string]any{
			{"variableName": "same", "generatorType": "random-words"},
			{"variableName": "same", "generatorType": "password"},
		},
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "变量名重复") {
		t.Fatalf("expected duplicate output variable error, got %v", err)
	}
}
