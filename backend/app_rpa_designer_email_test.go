package backend

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func rpaDesignerTestEmailTimestamp(offset time.Duration) string {
	return time.Now().Add(offset).UTC().Format(time.RFC3339Nano)
}

func TestNormalizeRpaDesignerSettingsPreservesEmailConfiguration(t *testing.T) {
	pool := `[{"email":"pool@example.com","enabled":true}]`
	service := `{"baseUrl":"https://worker.example.com","adminAuth":"secret"}`
	normalized := normalizeRpaDesignerSettings(map[string]interface{}{
		"emailAccountPoolJson":    pool,
		"cloudflareTempEmailJson": service,
	})
	if normalized["emailAccountPoolJson"] != pool {
		t.Fatalf("email account pool was not preserved: %#v", normalized["emailAccountPoolJson"])
	}
	if normalized["cloudflareTempEmailJson"] != service {
		t.Fatalf("email service config was not preserved: %#v", normalized["cloudflareTempEmailJson"])
	}
}

func TestRpaDesignerMergedEmailAPIConfigUsesNodeServiceJSON(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Settings: map[string]interface{}{
			"cloudflareTempEmailJson": `{"baseUrl":"https://legacy.example.com","adminAuth":"legacy"}`,
		},
	}
	service := rpaDesignerMergedEmailAPIConfig(runCtx, map[string]any{
		"cloudflareTempEmailJson": `{"baseUrl":"https://node.example.com","adminAuth":"node"}`,
		"baseUrl":                 "https://field.example.com",
	})
	if service["baseUrl"] != "https://field.example.com" || service["adminAuth"] != "node" {
		t.Fatalf("node email service config was not merged with field precedence: %#v", service)
	}
}

func TestRpaDesignerEmailNodeGenerateAndFormSource(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[{"email":"signup@example.com","enabled":true,"id":"acct-1"}]`,
		},
	}

	output, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":          "outlook-pool",
		"sessionKey":        "signup",
		"emailVariableName": "signupEmail",
	}, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("generate email: %v", err)
	}
	if output["address"] != "signup@example.com" || output["variable:signupEmail"] != "signup@example.com" {
		t.Fatalf("unexpected generate output: %#v", output)
	}
	rpaDesignerApplyNodeOutput(runCtx, output, "success")

	resolved := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":     "email-address",
		"emailSessionKey": "signup",
		"value":           "",
	}, runCtx)
	if resolved["value"] != "signup@example.com" {
		t.Fatalf("form did not resolve email address: %#v", resolved)
	}
}

func TestRpaDesignerFormsAutoDetectsEmptyCodeFieldFromEmailSession(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"emailAddress":          "signup@example.com",
			"__lastEmailSessionKey": "default",
			"__emailSessions": map[string]interface{}{
				"default": map[string]interface{}{
					"sessionKey": "default",
					"address":    "signup@example.com",
					"code":       "9F7-D0D",
				},
			},
		},
		LastOutput: map[string]interface{}{},
	}

	resolved := rpaDesignerResolveFormInputValue(map[string]any{
		"label":       "Code",
		"selector":    "#_R_35H5_-code",
		"valueSource": "text",
		"value":       "",
	}, runCtx)
	if resolved["valueSource"] != "email-code" || resolved["value"] != "9F7-D0D" {
		t.Fatalf("expected empty Code field to inherit latest email code, got %#v", resolved)
	}
}

func TestRpaDesignerEmailNodeGenerateOutlookPlusAlias(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[{"email":"base.user@outlook.com","enabled":true,"id":"acct-1"}]`,
		},
	}

	output, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":           "outlook-pool",
		"sessionKey":         "signup",
		"outlookAddressMode": "plus-alias",
		"aliasPrefix":        "trace",
		"aliasRandomLength":  6,
	}, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("generate outlook alias: %v", err)
	}
	address := stringFromAny(output["address"])
	if !regexp.MustCompile(`^base\.user\+trace-[a-z0-9]{6}@outlook\.com$`).MatchString(address) {
		t.Fatalf("unexpected alias address: %#v", output)
	}
	session := anyMapFromAny(output["variable:__lastEmailSession"])
	if session["accountEmail"] != "base.user@outlook.com" || session["generatedAlias"] != true {
		t.Fatalf("expected base account and generated alias metadata: %#v", session)
	}
	rpaDesignerApplyNodeOutput(runCtx, output, "success")
	account, ok := rpaDesignerEmailAccountForSession(runCtx, anyMapFromAny(runCtx.Variables["__lastEmailSession"]))
	if !ok || account["email"] != "base.user@outlook.com" {
		t.Fatalf("expected alias session to resolve base account, got ok=%v account=%#v", ok, account)
	}
}

func TestRpaDesignerOutlookAliasPoolDoesNotConsumeBaseAccount(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		RunID:     "designer-run-alias-pool",
		Variables: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[{"email":"base.user@outlook.com","enabled":true,"id":"acct-1"}]`,
		},
	}
	config := map[string]any{
		"provider":           "outlook-pool",
		"outlookAddressMode": "plus-alias",
		"aliasPrefix":        "trace",
		"aliasRandomLength":  6,
		"aliasPoolSize":      2,
	}

	first, err := app.rpaDesignerRunEmailGenerate(context.Background(), config, runCtx, "outlook-pool", "signup-1")
	if err != nil {
		t.Fatalf("first alias generate: %v", err)
	}
	second, err := app.rpaDesignerRunEmailGenerate(context.Background(), config, runCtx, "outlook-pool", "signup-2")
	if err != nil {
		t.Fatalf("second alias generate: %v", err)
	}
	if first["address"] == second["address"] || first["accountUsageStatus"] != "alias-reserved" || second["accountUsageStatus"] != "alias-reserved" {
		t.Fatalf("expected two independent aliases: first=%#v second=%#v", first, second)
	}
	if len(rpaDesignerEmailAccountUsage(runCtx)) != 0 {
		t.Fatalf("alias generation must not reserve the original account: %#v", rpaDesignerEmailAccountUsage(runCtx))
	}

	// 完成第一条别名的验证码输入，只应结算该别名；原始账号仍然可继续取别名。
	rpaDesignerApplyNodeOutput(runCtx, first, "success")
	firstSession := anyMapFromAny(first["variable:__lastEmailSession"])
	firstSession["code"] = "246810"
	received := rpaDesignerEmailCodeSessionOutput(config, runCtx, "signup-1", firstSession, "246810")
	rpaDesignerApplyNodeOutput(runCtx, received, "success")
	completed := rpaDesignerCompleteEmailCodeInput(runCtx, map[string]any{
		"valueSource":     "email-code",
		"emailSessionKey": "signup-1",
	})
	if completed == nil || completed["accountUsageStatus"] != "alias-completed" {
		t.Fatalf("expected alias completion without base-account completion: %#v", completed)
	}
	if len(rpaDesignerEmailAccountUsage(runCtx)) != 0 {
		t.Fatalf("alias completion must not mark the original account used: %#v", rpaDesignerEmailAccountUsage(runCtx))
	}

	third, err := app.rpaDesignerRunEmailGenerate(context.Background(), config, runCtx, "outlook-pool", "signup-3")
	if err != nil {
		t.Fatalf("third alias generate should create a new batch: %v", err)
	}
	if third["address"] == first["address"] || third["address"] == second["address"] || third["aliasBatchCreated"] != true {
		t.Fatalf("expected a fresh alias batch after exhaustion: %#v", third)
	}
	pools := anyMapFromAny(runCtx.Variables["__emailAliasPools"])
	entries := rpaDesignerEmailAliasEntries(pools["acct-1"])
	if len(entries) != 4 {
		t.Fatalf("expected two batches of two aliases, got %#v", entries)
	}
}

func TestRpaDesignerExtractEmailCodeUsesLatestMatchingAliasMessage(t *testing.T) {
	response := map[string]interface{}{
		"messages": []interface{}{
			map[string]interface{}{
				"receivedAt": "2026-07-31T10:05:00Z",
				"to":         "base.user+trace-new@outlook.com",
				"body":       "验证码 654321",
			},
			map[string]interface{}{
				"receivedAt": "2026-07-31T10:01:00Z",
				"to":         "base.user+trace-new@outlook.com",
				"body":       "验证码 123456",
			},
		},
	}
	code, _ := rpaDesignerExtractEmailCode(response, map[string]any{
		"targetEmail": "base.user+trace-new@outlook.com",
		"codeRegex":   `\b[0-9]{6}\b`,
	}, nil)
	if code != "654321" {
		t.Fatalf("expected latest matching alias code, got %q", code)
	}
}

func TestRpaDesignerEmailAliasMatchingRequiresCurrentAlias(t *testing.T) {
	config := map[string]any{}
	session := map[string]interface{}{
		"address":        "base.user+trace-abc123@outlook.com",
		"accountEmail":   "base.user@outlook.com",
		"mailboxEmail":   "base.user@outlook.com",
		"generatedAlias": true,
	}
	withBaseline := rpaDesignerEmailConfigWithSessionBaseline(config, map[string]any{}, session)
	targets := rpaDesignerEmailTargetAddresses(withBaseline, nil)
	if len(targets) != 1 || targets[0] != "base.user+trace-abc123@outlook.com" {
		t.Fatalf("expected only the current alias target, got %#v", targets)
	}
	if withBaseline["mailboxEmail"] != "base.user@outlook.com" || withBaseline["aliasRecipientEmail"] != "base.user+trace-abc123@outlook.com" {
		t.Fatalf("expected original mailbox and alias roles to remain separate: %#v", withBaseline)
	}
	if !rpaDesignerConfigBool(withBaseline, "requireEmailMessageTime", false) {
		t.Fatalf("expected alias sessions to require a reliable message time: %#v", withBaseline)
	}
	if !rpaDesignerEmailMessageMatchesTargets(map[string]any{"to": "base.user+trace-abc123@outlook.com"}, targets) {
		t.Fatalf("current alias recipient must match: %#v", targets)
	}
	if rpaDesignerEmailMessageMatchesTargetsWithPolicy(map[string]any{"to": "base.user@outlook.com"}, targets, true) {
		t.Fatalf("original mailbox must never satisfy an alias session: %#v", targets)
	}
	if rpaDesignerEmailMessageMatchesTargets(map[string]any{"to": "base.user+trace-other@outlook.com"}, targets) {
		t.Fatalf("another alias on the same mailbox must not match: %#v", targets)
	}
}

func TestRpaDesignerEmailAliasMatchingReadsUnknownDeliveryHeader(t *testing.T) {
	targets := []string{"base.user+trace-current@outlook.com"}
	message := map[string]any{
		"raw": "To: base.user@outlook.com\r\nX-Microsoft-Original-Target: base.user+trace-current@outlook.com\r\nFrom: noreply@x.ai\r\n\r\nCode N84-LMN",
	}
	if !rpaDesignerEmailMessageMatchesTargetsWithPolicy(message, targets, true) {
		t.Fatal("expected strict alias matching to recognize the current alias in delivery headers")
	}
	message["raw"] = "To: base.user@outlook.com\r\nFrom: noreply@x.ai\r\n\r\nQuoted base.user+trace-current@outlook.com"
	if rpaDesignerEmailMessageMatchesTargetsWithPolicy(message, targets, true) {
		t.Fatal("alias text in the message body must not satisfy strict recipient matching")
	}
}

func TestRpaDesignerExtractEmailCodeRequiresCurrentAliasInsteadOfMailboxFallback(t *testing.T) {
	config := rpaDesignerEmailConfigWithSessionBaseline(map[string]any{}, map[string]any{}, map[string]interface{}{
		"address":        "base.user+trace-current@outlook.com",
		"mailboxEmail":   "base.user@outlook.com",
		"generatedAlias": true,
	})
	code, _ := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{
			map[string]any{
				"receivedAt": "2026-08-04T10:05:00Z",
				"to":         "base.user@outlook.com",
				"body":       "fallback code 111111",
			},
			map[string]any{
				"receivedAt": "2026-08-04T10:04:00Z",
				"to":         "base.user+trace-current@outlook.com",
				"body":       "current alias code 222222",
			},
		},
	}, config, map[string]any{})
	if code != "222222" {
		t.Fatalf("expected current alias code before rewritten mailbox fallback, got %q", code)
	}
}

func TestRpaDesignerExtractEmailCodeRejectsOriginalMailboxOnlyMessageForAlias(t *testing.T) {
	config := rpaDesignerEmailConfigWithSessionBaseline(map[string]any{}, map[string]any{}, map[string]interface{}{
		"address":        "base.user+trace-current@outlook.com",
		"mailboxEmail":   "base.user@outlook.com",
		"generatedAlias": true,
	})
	code, _ := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{
			map[string]any{
				"receivedAt": "2026-08-04T10:05:00Z",
				"to":         "base.user@outlook.com",
				"body":       "wrong mailbox code 111111",
			},
		},
	}, config, map[string]any{})
	if code != "" {
		t.Fatalf("expected original mailbox message to be rejected for alias session, got %q", code)
	}
}

func TestRpaDesignerIMAPMessageLiteralKeepsAliasRecipientHeader(t *testing.T) {
	raw := "To: base.user+trace-current@outlook.com\r\nFrom: noreply@x.ai\r\nSubject: SpaceXAI confirmation code: HEI-QM6\r\nDate: Tue, 04 Aug 2026 19:27:00 +0800\r\nContent-Type: text/plain\r\n\r\nHEI-QM6"
	literal := rpaDesignerIMAPMessageLiteral([]string{
		"* 42 FETCH (UID 9001 BODY[] {" + strconv.Itoa(len(raw)) + "}",
		raw,
		")",
		"A0004 OK FETCH completed",
	})
	if literal != raw {
		t.Fatalf("expected RFC message literal without FETCH wrapper, got %q", literal)
	}
	recipients := rpaDesignerEmailMessageRecipients(map[string]any{"raw": literal})
	if len(recipients) != 1 || recipients[0] != "base.user+trace-current@outlook.com" {
		t.Fatalf("expected alias recipient from IMAP literal, got %#v", recipients)
	}
}

func TestRpaDesignerIMAPMessageLiteralIgnoresLongFetchWrapper(t *testing.T) {
	raw := "To: a+b@outlook.com\r\n\r\n123456"
	literal := rpaDesignerIMAPMessageLiteral([]string{
		"* 42 FETCH (UID 9001 FLAGS (\\Seen \\Answered \\Flagged) INTERNALDATE \"04-Aug-2026 19:27:32 +0800\" BODY[] {" + strconv.Itoa(len(raw)) + "}",
		raw,
		")",
		"A0004 OK FETCH completed",
	})
	if literal != raw {
		t.Fatalf("expected the RFC message instead of the longer FETCH wrapper, got %q", literal)
	}
}

func TestRpaDesignerIMAPInternalDate(t *testing.T) {
	parsed, ok := rpaDesignerIMAPInternalDate([]string{
		`* 115 FETCH (UID 115 INTERNALDATE "04-Aug-2026 19:27:32 +0800" BODY[] {42}`,
	})
	if !ok || parsed.Format(time.RFC3339) != "2026-08-04T19:27:32+08:00" {
		t.Fatalf("expected IMAP INTERNALDATE to be parsed, got %s, %v", parsed.Format(time.RFC3339), ok)
	}
}

func TestRpaDesignerEmailMessageRecipientsReadsOutlookInternetHeaders(t *testing.T) {
	recipients := rpaDesignerEmailMessageRecipients(map[string]any{
		"toRecipients": []any{map[string]any{"emailAddress": map[string]any{"address": "base.user@outlook.com"}}},
		"internetMessageHeaders": []any{
			map[string]any{"name": "X-Original-To", "value": "base.user+trace-current@outlook.com"},
		},
	})
	foundAlias := false
	for _, recipient := range recipients {
		if recipient == "base.user+trace-current@outlook.com" {
			foundAlias = true
			break
		}
	}
	if !foundAlias {
		t.Fatalf("expected alias from Outlook internet headers, got %#v", recipients)
	}
}

func TestRpaDesignerExtractEmailCodeUsesConfiguredBodySource(t *testing.T) {
	response := map[string]interface{}{
		"messages": []interface{}{
			map[string]interface{}{
				"receivedAt": "2026-08-02T05:00:00Z",
				"subject":    "你的 ChatGPT 临时验证码 10195002",
				"body":       "输入此临时验证码以继续：304862",
			},
		},
	}
	code, _ := rpaDesignerExtractEmailCode(response, map[string]any{
		"codeRegex":            `\b[0-9]{4,8}\b`,
		"codeExtractionSource": "body",
	}, nil)
	if code != "304862" {
		t.Fatalf("expected body verification code instead of subject/header number, got %q", code)
	}
}

func TestRpaDesignerExtractGitHubLaunchCodeFromBody(t *testing.T) {
	// The signup email contains "code below" before the actual eight-digit code.
	// Use a synthetic value, preserving the template shape without account data.
	code, _ := rpaDesignerExtractEmailCode(map[string]any{"messages": []any{map[string]any{
		"from": "GitHub <noreply@github.com>", "subject": "Your GitHub launch code",
		"body": "Here's your GitHub launch code!\nContinue signing up for GitHub by entering the code below:\n01234567\nOpen GitHub",
	}}}, map[string]any{
		"sender": "noreply@github.com", "codeExtractionSource": "body",
		"codeRegex": `(?i)(?:code|验证码|安全代码|verification|security|otp|pin|passcode)[^A-Za-z0-9]{0,40}([A-Za-z0-9]{2,12}(?:-[A-Za-z0-9]{2,12})?)|\b([0-9]{4,8})\b`,
	}, nil)
	if code != "01234567" {
		t.Fatalf("expected full eight-digit launch code, got %q", code)
	}
}

func TestRpaDesignerExtractEmailCodeSupportsSubjectSource(t *testing.T) {
	response := map[string]interface{}{
		"messages": []interface{}{
			map[string]interface{}{
				"subject": "验证码 10195002",
				"body":    "正文中的另一个数字 304862",
			},
		},
	}
	code, _ := rpaDesignerExtractEmailCode(response, map[string]any{
		"codeRegex":            `\b[0-9]{4,8}\b`,
		"codeExtractionSource": "subject",
	}, nil)
	if code != "10195002" {
		t.Fatalf("expected subject verification code, got %q", code)
	}
}

func TestRpaDesignerEmailMessageBodySourceDecodesRawMIMEWithoutHeaders(t *testing.T) {
	response := map[string]interface{}{
		"messages": []interface{}{
			map[string]interface{}{
				"raw": "From: noreply@example.com\r\nSubject: ChatGPT verification\r\nX-AntiSpam: 10195002\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n输入此临时验证码以继续：304862",
			},
		},
	}
	code, _ := rpaDesignerExtractEmailCode(response, map[string]any{
		"codeRegex":            `\b[0-9]{4,8}\b`,
		"codeExtractionSource": "body",
	}, nil)
	if code != "304862" {
		t.Fatalf("expected raw MIME body code without anti-spam header, got %q", code)
	}
}

func TestRpaDesignerEmailSenderFilterReadsRawFromHeader(t *testing.T) {
	message := map[string]any{
		"raw": "From: OpenAI <noreply@tm.openai.com>\r\nTo: base.user+trace-abc123@outlook.com\r\nSubject: 你的 ChatGPT 临时验证码\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n输入此临时验证码以继续：304862",
	}
	searchText := rpaDesignerEmailMessageSenderFilterText(message)
	if !rpaDesignerEmailTextMatchesAnyFilter(searchText, []string{"noreply@tm.openai.com"}) {
		t.Fatalf("expected sender filter to include the MIME From header, got %q", searchText)
	}
	if code := rpaDesignerExtractVerificationCode(rpaDesignerEmailMessageCodeText(message, "body"), `\b[0-9]{6}\b`); code != "304862" {
		t.Fatalf("expected sender filtering to preserve body-only code extraction, got %q", code)
	}
}

func TestRpaDesignerEmailCodeFallsBackWhenTemplateLanguageChanges(t *testing.T) {
	body := "Enter this temporary verification code to continue:\n463256"
	chineseOnlyPattern := `(?i)(?:输入此临时验证码以继续|临时验证码|验证码)[^0-9]{0,40}([0-9]{6})`
	if code := rpaDesignerExtractVerificationCodeWithFallback(body, chineseOnlyPattern); code != "463256" {
		t.Fatalf("expected built-in body fallback to handle the English template, got %q", code)
	}
}

func TestRpaDesignerEmailAccountSequentialPoolRotatesWithinRun(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[
				{"email":"first@example.com","enabled":true,"id":"first"},
				{"email":"second@example.com","enabled":true,"id":"second"}
			]`,
		},
	}

	config := map[string]any{
		"provider":      "outlook-pool",
		"poolStrategy":  "sequential",
		"poolCursorKey": "signup-flow",
		"sessionKey":    "signup",
	}
	first, err := app.rpaDesignerRunEmailGenerate(context.Background(), config, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("first generate email: %v", err)
	}
	second, err := app.rpaDesignerRunEmailGenerate(context.Background(), config, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("second generate email: %v", err)
	}
	third, err := app.rpaDesignerRunEmailGenerate(context.Background(), config, runCtx, "outlook-pool", "signup")

	if first["address"] != "first@example.com" || second["address"] != "second@example.com" {
		t.Fatalf("sequential pool did not allocate fresh accounts: first=%#v second=%#v", first, second)
	}
	if err == nil || third != nil {
		t.Fatalf("expected pool exhaustion instead of reusing a reserved account: output=%#v err=%v", third, err)
	}
}

func TestRpaDesignerEmailAccountPoolSkipsCompletedAccounts(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"receivedAt":"` + rpaDesignerTestEmailTimestamp(time.Minute) + `","from":"noreply@example.com","subject":"验证","body":"验证码 246810"}]}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		RunID:      "designer-run-email-usage",
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[
				{"id":"first","email":"first@example.com","enabled":true,"receiveUrl":"` + server.URL + `?email={{email}}","checkMethod":"api"},
				{"id":"second","email":"second@example.com","enabled":true,"receiveUrl":"` + server.URL + `?email={{email}}","checkMethod":"api"}
			]`,
		},
	}

	first, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":     "outlook-pool",
		"sessionKey":   "signup",
		"poolStrategy": "sequential",
	}, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("first generate email: %v", err)
	}
	if first["email"] != "first@example.com" {
		t.Fatalf("expected first account, got %#v", first)
	}
	rpaDesignerApplyNodeOutput(runCtx, first, "success")

	received, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"mode":           "receive-code",
		"sessionKey":     "signup",
		"checkMethod":    "auto",
		"pollIntervalMs": 1,
		"timeoutMs":      1000,
	}, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("receive code: %v", err)
	}
	if received["code"] != "246810" || received["accountUsageStatus"] != "reserved" || received["lifecycleStatus"] != "code_received" {
		t.Fatalf("expected code_received/reserved usage output, got %#v", received)
	}
	rpaDesignerApplyNodeOutput(runCtx, received, "success")
	completed := rpaDesignerCompleteEmailCodeInput(runCtx, map[string]any{
		"valueSource":     "email-code",
		"emailSessionKey": "signup",
	})
	if completed == nil || completed["emailCycleCompleted"] != true || completed["accountUsageStatus"] != "completed" {
		t.Fatalf("expected completion after successful code form input, got %#v", completed)
	}
	rpaDesignerApplyNodeOutput(runCtx, completed, "success")

	second, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":     "outlook-pool",
		"sessionKey":   "signup-2",
		"poolStrategy": "sequential",
	}, runCtx, "outlook-pool", "signup-2")
	if err != nil {
		t.Fatalf("second generate email: %v", err)
	}
	if second["email"] != "second@example.com" {
		t.Fatalf("expected unused second account after first completed, got %#v", second)
	}
}

func TestRpaDesignerEmailCodeTemplateFormCompletesCycle(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		RunID:     "designer-run-email-template",
		Variables: map[string]interface{}{},
	}
	generated := rpaDesignerEmailSessionOutput(map[string]any{}, runCtx, "signup", map[string]interface{}{
		"provider":   "cloudflare-temp",
		"sessionKey": "signup",
		"address":    "signup@example.com",
		"email":      "signup@example.com",
		"createdAt":  time.Now().Format(time.RFC3339Nano),
	}, "", true)
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")
	receivedSession := anyMapFromAny(generated["variable:__lastEmailSession"])
	receivedSession["code"] = "MZ5-FIJ"
	received := rpaDesignerEmailCodeSessionOutput(map[string]any{}, runCtx, "signup", receivedSession, "MZ5-FIJ")
	rpaDesignerApplyNodeOutput(runCtx, received, "success")

	completed := rpaDesignerCompleteEmailCodeInput(runCtx, map[string]any{
		"valueSource":     "text",
		"emailSessionKey": "signup",
		"value":           "MZ5-FIJ",
	})
	if completed == nil || completed["emailCycleCompleted"] != true {
		t.Fatalf("expected rendered emailCode template to complete cycle, got %#v", completed)
	}
}

func TestRpaDesignerEmailNodeGenerateUsesSpecifiedOutlookAccount(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[
				{"id":"first-id","email":"first@example.com","enabled":true},
				{"id":"second-id","email":"second@example.com","enabled":true}
			]`,
		},
	}

	output, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":     "outlook-pool",
		"sessionKey":   "signup",
		"poolStrategy": "sequential",
		"accountEmail": "second-id",
	}, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("generate specified outlook account: %v", err)
	}
	if output["address"] != "second@example.com" || output["accountId"] != "second-id" {
		t.Fatalf("specified account was not used: %#v", output)
	}
}

func TestRpaDesignerEmailNodeGenerateSpecifiedOutlookAccountMissing(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[{"id":"first-id","email":"first@example.com","enabled":true}]`,
		},
	}

	_, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":     "outlook-pool",
		"sessionKey":   "signup",
		"accountEmail": "missing@example.com",
	}, runCtx, "outlook-pool", "signup")
	if err == nil || !strings.Contains(err.Error(), "未找到已启用账号") {
		t.Fatalf("expected missing specified account error, got %v", err)
	}
}

func TestRpaDesignerEmailNodeReceiveCodeFromAPI(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"from":"noreply@x.ai","subject":"验证您的邮箱","body":"您的验证码是 483920，请在页面输入。"}]}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
	}
	generated := rpaDesignerEmailSessionOutput(map[string]any{
		"emailVariableName": "emailAddress",
	}, runCtx, "signup", map[string]interface{}{
		"provider":   "api",
		"sessionKey": "signup",
		"address":    "signup@example.com",
		"email":      "signup@example.com",
	}, "", true)
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider":         "api",
		"sessionKey":       "signup",
		"receiveUrl":       server.URL,
		"receiveMethod":    "GET",
		"sender":           "noreply@x.ai",
		"codeVariableName": "signupCode",
		"timeoutMs":        2000,
		"pollIntervalMs":   500,
	}, runCtx, "api", "signup")
	if err != nil {
		t.Fatalf("receive code: %v", err)
	}
	if output["code"] != "483920" || output["variable:signupCode"] != "483920" {
		t.Fatalf("unexpected receive output: %#v", output)
	}
	rpaDesignerApplyNodeOutput(runCtx, output, "success")

	resolved := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":     "email-code",
		"emailSessionKey": "signup",
	}, runCtx)
	if resolved["value"] != "483920" {
		t.Fatalf("form did not resolve email code: %#v", resolved)
	}
}

func TestRpaDesignerEmailNodeReceiveCodeFiltersSenderBeforeLatest(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"receivedAt":"2026-07-30T10:05:00Z","from":"marketing@example.com","subject":"活动","body":"code 111111"},{"receivedAt":"2026-07-30T10:03:00Z","from":"noreply@x.ai","subject":"验证您的邮箱","body":"code 222222"}]}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
	}
	generated := rpaDesignerEmailSessionOutput(map[string]any{}, runCtx, "signup", map[string]interface{}{
		"provider":   "api",
		"sessionKey": "signup",
		"address":    "signup@example.com",
		"email":      "signup@example.com",
		"createdAt":  "2026-07-30T10:00:00Z",
	}, "", true)
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider":       "api",
		"sessionKey":     "signup",
		"receiveUrl":     server.URL,
		"receiveMethod":  "GET",
		"sender":         "noreply@x.ai",
		"timeoutMs":      2000,
		"pollIntervalMs": 500,
	}, runCtx, "api", "signup")
	if err != nil {
		t.Fatalf("receive code with sender filter: %v", err)
	}
	if output["code"] != "222222" {
		t.Fatalf("sender filter should choose matching sender before latest unrelated message: %#v", output)
	}
	lastMessage := anyMapFromAny(output["lastMessage"])
	if !strings.Contains(strings.ToLower(stringFromAny(lastMessage["from"])), "noreply@x.ai") {
		t.Fatalf("sender filter selected wrong message summary: %#v", output)
	}
}

func TestRpaDesignerEmailAPIReceiveIgnoresStaleIMAPCheckMethod(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/create":
			_, _ = w.Write([]byte(`{"email":"signup@example.com","sessionId":"sid-api"}`))
		case "/receive":
			_, _ = w.Write([]byte(`{"messages":[{"from":"noreply@x.ai","subject":"验证","body":"code 112244"}]}`))
		default:
			t.Fatalf("unexpected email API path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailApiJson": `{"createUrl":"` + server.URL + `/create","receiveUrl":"` + server.URL + `/receive?email={{email}}","receiveMethod":"GET"}`,
		},
	}
	generated, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":   "api",
		"sessionKey": "signup",
	}, runCtx, "api", "signup")
	if err != nil {
		t.Fatalf("generate api email: %v", err)
	}
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider":       "api",
		"sessionKey":     "signup",
		"checkMethod":    "imap",
		"timeoutMs":      2000,
		"pollIntervalMs": 500,
	}, runCtx, "api", "signup")
	if err != nil {
		t.Fatalf("receive api code with stale imap method: %v", err)
	}
	session := anyMapFromAny(output["variable:__lastEmailSession"])
	if output["code"] != "112244" || session["requestedCheckMethod"] != "imap" || session["effectiveCheckMethod"] != "api" {
		t.Fatalf("api receive did not override stale check method: output=%#v session=%#v", output, session)
	}
}

func TestRpaDesignerEmailOutputKeepsDiagnosticsAfterCompaction(t *testing.T) {
	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{}}
	output := rpaDesignerEmailSessionOutput(map[string]any{}, runCtx, "signup", map[string]interface{}{
		"provider":             "cloudflare-temp",
		"sessionKey":           "signup",
		"address":              "signup@example.com",
		"email":                "signup@example.com",
		"sessionId":            "sid-1",
		"requestedProvider":    "cloudflare-temp",
		"effectiveProvider":    "cloudflare-temp",
		"requestedCheckMethod": "graph",
		"effectiveCheckMethod": "api",
		"filterAfterTimestamp": "2026-07-30T10:00:00Z",
		"receivedAt":           "2026-07-30T10:01:00Z",
		"lastMessage":          map[string]interface{}{"from": "noreply@x.ai", "subject": "验证码", "id": "m-1", "date": "2026-07-30T10:01:00Z"},
	}, "112244", false)

	compacted := rpaDesignerCompactStepOutput(output)
	if compacted["requestedCheckMethod"] != "graph" || compacted["effectiveCheckMethod"] != "api" || compacted["sessionId"] != "sid-1" {
		t.Fatalf("compacted email output lost diagnostic fields: %#v", compacted)
	}
	lastMessage := anyMapFromAny(compacted["lastMessage"])
	if lastMessage["from"] != "noreply@x.ai" || lastMessage["subject"] != "验证码" {
		t.Fatalf("compacted email output lost message summary: %#v", compacted["lastMessage"])
	}
	sessionSummary := anyMapFromAny(compacted["variable:__lastEmailSession"])
	if sessionSummary["type"] != "object" || sessionSummary["keyCount"] == nil {
		t.Fatalf("expected variable email session to stay summarized, got %#v", sessionSummary)
	}
}

func TestRpaDesignerEmailSessionSurvivesInterveningNodeOutput(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"from":"noreply@x.ai","subject":"验证","body":"code 915734"}]}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
	}
	generated, err := app.rpaDesignerRunEmail(context.Background(), map[string]any{
		"mode":       "generate",
		"provider":   "api",
		"sessionKey": "signup",
		"domain":     "example.com",
	}, runCtx)
	if err != nil {
		t.Fatalf("generate email through node entry: %v", err)
	}
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")
	rpaDesignerApplyNodeOutput(runCtx, map[string]interface{}{"ok": true, "value": "intervening-click"}, "success")

	output, err := app.rpaDesignerRunEmail(context.Background(), map[string]any{
		"mode":           "receive-code",
		"provider":       "api",
		"receiveUrl":     server.URL,
		"receiveMethod":  "GET",
		"timeoutMs":      2000,
		"pollIntervalMs": 500,
	}, runCtx)
	if err != nil {
		t.Fatalf("receive code with implicit session: %v", err)
	}
	if output["code"] != "915734" || output["sessionKey"] != "signup" {
		t.Fatalf("email session was not reused after intervening output: %#v", output)
	}
}

func TestRpaDesignerEmailRegistrationLineGenerateReceiveAndFillForms(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/create":
			_, _ = w.Write([]byte(`{"email":"signup@example.com","sessionId":"session-1"}`))
		case "/receive":
			if r.URL.Query().Get("email") != "signup@example.com" || r.URL.Query().Get("sid") != "session-1" {
				t.Fatalf("receive template values were not rendered: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"messages":[{"receivedAt":"` + rpaDesignerTestEmailTimestamp(time.Minute) + `","from":"updates@example.com","subject":"欢迎","body":"old code 111111"},{"receivedAt":"` + rpaDesignerTestEmailTimestamp(2*time.Minute) + `","from":"noreply@x.ai","subject":"验证您的邮箱","body":"您的验证码是 654321"}]}`))
		default:
			t.Fatalf("unexpected email API path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailApiJson": `{"createUrl":"` + server.URL + `/create","receiveUrl":"` + server.URL + `/receive?email={{email}}&sid={{sessionId}}","receiveMethod":"GET"}`,
		},
	}

	generated, err := app.rpaDesignerRunEmail(context.Background(), map[string]any{
		"mode":              "generate",
		"provider":          "api",
		"sessionKey":        "signup",
		"emailVariableName": "signupEmail",
	}, runCtx)
	if err != nil {
		t.Fatalf("generate registration email: %v", err)
	}
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	emailForm := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":     "email-address",
		"emailSessionKey": "signup",
		"value":           "",
	}, runCtx)
	if emailForm["value"] != "signup@example.com" {
		t.Fatalf("email form did not read generated address: %#v", emailForm)
	}

	rpaDesignerApplyNodeOutput(runCtx, map[string]interface{}{"ok": true, "clicked": "submit-email"}, "success")
	rpaDesignerApplyNodeOutput(runCtx, map[string]interface{}{"ok": true, "clicked": "open-verification"}, "success")

	received, err := app.rpaDesignerRunEmail(context.Background(), map[string]any{
		"mode":           "receive-code",
		"sessionKey":     "signup",
		"timeoutMs":      2000,
		"pollIntervalMs": 500,
	}, runCtx)
	if err != nil {
		t.Fatalf("receive registration code: %v", err)
	}
	rpaDesignerApplyNodeOutput(runCtx, received, "success")

	codeForm := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":              "email-code",
		"emailSessionKey":          "signup",
		"splitValueAcrossElements": true,
	}, runCtx)
	if codeForm["value"] != "654321" {
		t.Fatalf("code form did not read received code: %#v", codeForm)
	}
}

func TestRpaDesignerEmailInlineWorkflowKeepsSessionAcrossInterveningNode(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/create":
			_, _ = w.Write([]byte(`{"email":"runner-signup@example.com","sessionId":"runner-session-1"}`))
		case "/receive":
			if r.URL.Query().Get("email") != "runner-signup@example.com" || r.URL.Query().Get("sid") != "runner-session-1" {
				t.Fatalf("receive template values were not rendered from runner session: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"messages":[{"receivedAt":"` + rpaDesignerTestEmailTimestamp(time.Minute) + `","from":"noreply@x.ai","subject":"验证您的邮箱","body":"验证码 864209"}]}`))
		default:
			t.Fatalf("unexpected email API path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		LastOK:     true,
		RunID:      "designer-run-email-inline",
		WorkflowID: "workflow-email-inline",
		Settings: map[string]interface{}{
			"emailApiJson": `{"createUrl":"` + server.URL + `/create","receiveUrl":"` + server.URL + `/receive?email={{email}}&sid={{sessionId}}","receiveMethod":"GET"}`,
		},
	}
	definition := rpaDesignerWorkflowDefinition{
		SchemaVersion: 1,
		Nodes: []rpaDesignerWorkflowNode{
			{ID: "trigger", Type: "trigger", Label: "触发器", Config: map[string]any{}},
			{ID: "generate-email", Type: "email", Label: "生成邮箱", Config: map[string]any{
				"mode":              "generate",
				"provider":          "api",
				"sessionKey":        "signup",
				"emailVariableName": "signupEmail",
			}},
			{ID: "intervening-delay", Type: "delay", Label: "中间节点", Config: map[string]any{"time": 1}},
			{ID: "receive-code", Type: "email", Label: "接收验证码", Config: map[string]any{
				"mode":             "receive-code",
				"sessionKey":       "signup",
				"timeoutMs":        2000,
				"pollIntervalMs":   500,
				"codeVariableName": "signupCode",
			}},
		},
		Edges: []rpaDesignerWorkflowEdge{
			{ID: "e1", Source: "trigger", Target: "generate-email"},
			{ID: "e2", Source: "generate-email", Target: "intervening-delay"},
			{ID: "e3", Source: "intervening-delay", Target: "receive-code"},
		},
	}

	steps, err := app.rpaDesignerRunInlineDefinition(context.Background(), &rpaDesignerTargetSession{}, definition, runCtx, "", 10)
	if err != nil {
		t.Fatalf("run inline email workflow: %v", err)
	}
	if len(steps) != 4 {
		t.Fatalf("expected 4 executed steps, got %d: %#v", len(steps), steps)
	}
	for _, step := range steps {
		if step.Status != "success" {
			t.Fatalf("expected step success, got %#v", step)
		}
	}
	if runCtx.Variables["signupEmail"] != "runner-signup@example.com" || runCtx.Variables["signupCode"] != "864209" {
		t.Fatalf("email variables were not preserved through runner workflow: %#v", runCtx.Variables)
	}
	codeForm := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":     "email-code",
		"emailSessionKey": "signup",
	}, runCtx)
	if codeForm["value"] != "864209" {
		t.Fatalf("form source could not read runner email code: %#v", codeForm)
	}
}

func TestRpaDesignerEmailNodeExecuteKeepsEmailTemplateUntilSessionExists(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("email") != "signup@example.com" || r.URL.Query().Get("sid") != "session-1" {
			t.Fatalf("email execute path rendered template too early: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"from":"noreply@x.ai","subject":"验证","body":"code 246813"}]}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
	}
	generated := rpaDesignerEmailSessionOutput(map[string]any{}, runCtx, "signup", map[string]interface{}{
		"provider":   "api",
		"sessionKey": "signup",
		"address":    "signup@example.com",
		"email":      "signup@example.com",
		"sessionId":  "session-1",
		"createdAt":  time.Now().Add(-time.Minute).Format(time.RFC3339Nano),
	}, "", true)
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.executeRpaDesignerNode(context.Background(), &rpaDesignerTargetSession{}, rpaDesignerWorkflowNode{
		ID:    "email-receive",
		Type:  "email",
		Label: "邮箱",
		Config: map[string]any{
			"mode":           "receive-code",
			"provider":       "api",
			"sessionKey":     "signup",
			"receiveUrl":     server.URL + "/receive?email={{email}}&sid={{sessionId}}",
			"receiveMethod":  "GET",
			"timeoutMs":      1000,
			"pollIntervalMs": 500,
		},
	}, runCtx)
	if err != nil {
		t.Fatalf("execute email node receive: %v", err)
	}
	if output["code"] != "246813" {
		t.Fatalf("unexpected execute email output: %#v", output)
	}
}

func TestRpaDesignerEmailReceiveInheritsSessionProviderOverNodeDefault(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/create":
			_, _ = w.Write([]byte(`{"email":"signup@example.com","sessionId":"sid-api"}`))
		case "/receive":
			_, _ = w.Write([]byte(`{"messages":[{"from":"noreply@x.ai","subject":"验证","body":"code 314159"}]}`))
		default:
			t.Fatalf("unexpected email API path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[{"email":"signup@example.com","enabled":true,"appPassword":"fake-password","checkMethod":"auto"}]`,
			"emailApiJson":         `{"createUrl":"` + server.URL + `/create","receiveUrl":"` + server.URL + `/receive?email={{email}}","receiveMethod":"GET"}`,
		},
	}

	generated, err := app.rpaDesignerRunEmail(context.Background(), map[string]any{
		"mode":       "generate",
		"provider":   "api",
		"sessionKey": "signup",
	}, runCtx)
	if err != nil {
		t.Fatalf("generate api email: %v", err)
	}
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmail(context.Background(), map[string]any{
		"mode":           "receive-code",
		"provider":       "outlook-pool",
		"sessionKey":     "signup",
		"timeoutMs":      2000,
		"pollIntervalMs": 500,
	}, runCtx)
	if err != nil {
		t.Fatalf("receive api code should inherit session provider: %v", err)
	}
	lastSession := anyMapFromAny(output["variable:__lastEmailSession"])
	if output["code"] != "314159" || output["provider"] != "api" || lastSession["effectiveProvider"] != "api" || lastSession["requestedProvider"] != "outlook-pool" {
		t.Fatalf("receive did not inherit api provider from session: %#v", output)
	}
}

func TestRpaDesignerFormEmailSourceCanUseLastOutputSession(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		LastOutput: map[string]interface{}{
			"variable:__lastEmailSessionKey": "signup",
			"variable:__lastEmailSession": map[string]interface{}{
				"provider":   "api",
				"sessionKey": "signup",
				"address":    "signup@example.com",
				"email":      "signup@example.com",
				"code":       "112233",
			},
		},
	}

	emailResolved := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":     "email-address",
		"emailSessionKey": "signup",
	}, runCtx)
	codeResolved := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":     "email-code",
		"emailSessionKey": "signup",
	}, runCtx)

	if emailResolved["value"] != "signup@example.com" || codeResolved["value"] != "112233" {
		t.Fatalf("form did not resolve email session from last output: email=%#v code=%#v", emailResolved, codeResolved)
	}
}

func TestRpaDesignerEmailReceiveWithoutSessionKeyFollowsEmailAddressVariable(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{
			"emailAddress":          "current@example.com",
			"__lastEmailSessionKey": "old",
			"__emailSessions": map[string]interface{}{
				"old": map[string]interface{}{
					"sessionKey": "old",
					"address":    "old@example.com",
				},
				"current": map[string]interface{}{
					"sessionKey": "current",
					"address":    "current@example.com",
				},
			},
		},
		LastOutput: map[string]interface{}{},
	}

	session, key, ok := rpaDesignerEmailSessionWithKey(runCtx, "")
	if !ok || key != "current" || stringFromAny(session["address"]) != "current@example.com" {
		t.Fatalf("receive did not follow emailAddress variable: key=%q ok=%v session=%#v", key, ok, session)
	}
}

func TestRpaDesignerFormEmailSourceCanUseDirectEmailLastOutput(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		LastOutput: map[string]interface{}{
			"ok":         true,
			"provider":   "api",
			"sessionKey": "signup",
			"email":      "signup@example.com",
			"code":       "445566",
		},
	}

	resolved := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":     "email-code",
		"emailSessionKey": "signup",
	}, runCtx)
	if resolved["value"] != "445566" {
		t.Fatalf("form did not resolve code from direct email last output: %#v", resolved)
	}
}

func TestRpaDesignerFormEmailSourceReportsMissingSession(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
	}

	resolved := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":     "email-address",
		"emailSessionKey": "signup",
	}, runCtx)
	message := stringFromAny(resolved["__resolveError"])
	if !strings.Contains(message, "未找到邮箱会话: signup") {
		t.Fatalf("expected missing email session error, got %#v", resolved)
	}
}

func TestRpaDesignerFormEmailCodeSourceReportsMissingCode(t *testing.T) {
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		LastOutput: map[string]interface{}{
			"variable:__lastEmailSessionKey": "signup",
			"variable:__lastEmailSession": map[string]interface{}{
				"provider":   "api",
				"sessionKey": "signup",
				"address":    "signup@example.com",
			},
		},
	}

	resolved := rpaDesignerResolveFormInputValue(map[string]any{
		"valueSource":     "email-code",
		"emailSessionKey": "signup",
	}, runCtx)
	message := stringFromAny(resolved["__resolveError"])
	if !strings.Contains(message, "邮箱会话还没有验证码") {
		t.Fatalf("expected missing email code error, got %#v", resolved)
	}
}

func TestRpaDesignerRunFormsEmailAddressSourceFailsBeforeBrowserWithoutSession(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
	}

	_, err := app.rpaDesignerRunForms(context.Background(), &rpaDesignerTargetSession{}, map[string]any{
		"selector":        "input[data-testid=\"email\"]",
		"valueSource":     "email-address",
		"emailSessionKey": "signup",
	}, runCtx)
	if err == nil || !strings.Contains(err.Error(), "未找到邮箱会话: signup") {
		t.Fatalf("expected runtime forms missing email session error, got %v", err)
	}
}

func TestRpaDesignerRunFormsEmailCodeSourceFailsBeforeBrowserWithoutCode(t *testing.T) {
	app := &App{}
	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		LastOutput: map[string]interface{}{
			"variable:__lastEmailSessionKey": "signup",
			"variable:__lastEmailSession": map[string]interface{}{
				"provider":   "api",
				"sessionKey": "signup",
				"address":    "signup@example.com",
			},
		},
	}

	_, err := app.rpaDesignerRunForms(context.Background(), &rpaDesignerTargetSession{}, map[string]any{
		"selector":        ".otp-group input",
		"valueSource":     "email-code",
		"emailSessionKey": "signup",
	}, runCtx)
	if err == nil || !strings.Contains(err.Error(), "邮箱会话还没有验证码") {
		t.Fatalf("expected runtime forms missing email code error, got %v", err)
	}
}

func TestRpaDesignerFormsExpressionSplitCanUseDescendantInputs(t *testing.T) {
	expression := rpaDesignerFormsExpression(map[string]any{
		"selector":                 ".otp-group",
		"findBy":                   "cssSelector",
		"value":                    "483920",
		"splitValueAcrossElements": true,
	})

	for _, fragment := range []string{
		"const selectedItems = findAll(cfg)",
		"const elementsForSplit = collectFormFillTargets(selectedItems)",
		"item.querySelectorAll",
		"input, textarea, select",
		"inputChunkSize",
		"collectFormFillTargets([el])",
		"beforeinput",
		"KeyboardEvent",
		"splitValueAcrossElements: true",
	} {
		if !strings.Contains(expression, fragment) {
			t.Fatalf("forms expression does not include %q:\n%s", fragment, expression)
		}
	}
}

func TestRpaDesignerFormsFocusExpressionCanFocusDescendantInput(t *testing.T) {
	expression := rpaDesignerFormsFocusExpression(map[string]any{
		"selector": ".otp-field-wrapper",
		"findBy":   "cssSelector",
	})
	if !strings.Contains(expression, "formFillTarget(findOne(cfg))") {
		t.Fatalf("forms focus expression does not resolve a wrapper's descendant input:\n%s", expression)
	}
}

func TestRpaDesignerFormsExpressionAutoSplitsEmailCodeAcrossMultipleInputs(t *testing.T) {
	expression := rpaDesignerFormsExpression(map[string]any{
		"selector":    ".otp-group input",
		"findBy":      "cssSelector",
		"value":       "483920",
		"valueSource": "email-code",
	})

	for _, fragment := range []string{
		"autoSplitEmailCode",
		`["email-code", "sms-code", "verification-code", "code"].includes(valueSource)`,
		"elementsForSplit.length > 1",
		"splitValueAcrossElements: true",
	} {
		if !strings.Contains(expression, fragment) {
			t.Fatalf("forms expression does not include %q:\n%s", fragment, expression)
		}
	}
}

func TestRpaDesignerFormFieldConfigsKeepOnlyRunnableControls(t *testing.T) {
	fields := rpaDesignerFormFieldConfigs([]any{
		map[string]any{"id": "first", "selector": "input[name=first]", "type": "text-field", "value": "Ada"},
		map[string]any{"id": "missing-selector", "type": "select"},
		map[string]any{"id": "country", "selector": "select[name=country]", "type": "select", "valueSource": "variable", "valueVariableName": "country"},
	})
	if len(fields) != 2 {
		t.Fatalf("expected two runnable form fields, got %d: %#v", len(fields), fields)
	}
	if got := stringFromAny(fields[1]["valueVariableName"]); got != "country" {
		t.Fatalf("expected per-field variable binding to be preserved, got %q", got)
	}
}

func TestRpaDesignerFormFieldConfigsSkipEmptyNonInteractiveWrapper(t *testing.T) {
	fields := rpaDesignerFormFieldConfigs([]any{
		map[string]any{
			"selector":    "#code",
			"valueSource": "email-code",
			"value":       "",
			"formPreview": map[string]any{"tagName": "input", "isFormControl": true},
		},
		map[string]any{
			"selector":    "div.field-wrapper",
			"valueSource": "text",
			"value":       "",
			"formPreview": map[string]any{"tagName": "div", "isFormControl": false, "contentEditable": false},
		},
	})
	if len(fields) != 1 || stringFromAny(fields[0]["selector"]) != "#code" {
		t.Fatalf("expected empty non-interactive wrapper to be skipped, got %#v", fields)
	}
}

func TestRpaDesignerFormsRejectEmptyFormFieldList(t *testing.T) {
	app := &App{}
	_, err := app.rpaDesignerRunForms(context.Background(), &rpaDesignerTargetSession{}, map[string]any{
		"formFields": []any{},
	}, &rpaDesignerRunContext{Variables: map[string]interface{}{}, LastOutput: map[string]interface{}{}})
	if err == nil || !strings.Contains(err.Error(), "表单字段列表至少需要配置一个控件") {
		t.Fatalf("expected empty form field list validation error, got %v", err)
	}
}

func TestRpaElementSelectorScriptIncludesFormControlListCapture(t *testing.T) {
	script := rpaElementSelectorInjectionScript("list-root", `{"purpose":"form-controls"}`)
	for _, fragment := range []string{
		"formRootFor",
		"formControlsFor",
		"formControls",
		"form-controls",
		"input, select, textarea",
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("element selector script does not include %q", fragment)
		}
	}
}

func TestRpaDesignerFormsNeedCDPFallbackOnlyWhenWriteBackDiffers(t *testing.T) {
	config := map[string]any{
		"type":       "text-field",
		"value":      "9F7-D0D",
		"clearValue": true,
	}

	if expected, needed := rpaDesignerFormsNeedCDPFallback(config, map[string]interface{}{"value": ""}); !needed || expected != "9F7-D0D" {
		t.Fatalf("expected CDP fallback for an empty readback, got expected=%q needed=%v", expected, needed)
	}
	if _, needed := rpaDesignerFormsNeedCDPFallback(config, map[string]interface{}{"value": "9F7-D0D"}); needed {
		t.Fatal("did not expect CDP fallback when the form value was written")
	}
	if _, needed := rpaDesignerFormsNeedCDPFallback(map[string]any{
		"type":  "select",
		"value": "9F7-D0D",
	}, map[string]interface{}{"value": ""}); needed {
		t.Fatal("did not expect text-entry fallback for a select control")
	}
}

func TestRpaDesignerEmailAccountTestWithReceiveAPI(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[]}`))
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailAccountTest(context.Background(), RpaDesignerEmailAccountTestInput{
		Account: map[string]interface{}{
			"email":      "signup@example.com",
			"receiveUrl": server.URL,
		},
	})
	if err != nil {
		t.Fatalf("test account: %v", err)
	}
	if result == nil || !result.OK || result.Method != "api" {
		t.Fatalf("unexpected test result: %#v", result)
	}
}

func TestRpaDesignerEmailAccountTestRendersReceiveAPITemplate(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("email") != "signup@example.com" {
			t.Fatalf("email placeholder was not rendered: %s", r.URL.RawQuery)
		}
		if r.URL.Query().Get("sid") != "acct-1" {
			t.Fatalf("session placeholder was not rendered: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[]}`))
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailAccountTest(context.Background(), RpaDesignerEmailAccountTestInput{
		Account: map[string]interface{}{
			"id":         "acct-1",
			"email":      "signup@example.com",
			"receiveUrl": server.URL + "/receive?email={{email}}&sid={{sessionId}}",
		},
	})
	if err != nil {
		t.Fatalf("test account with template: %v", err)
	}
	if result == nil || !result.OK || result.Method != "api" {
		t.Fatalf("unexpected test result: %#v", result)
	}
}

func TestRpaDesignerEmailAccountTestAutoPrefersReceiveAPI(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/receive" {
			t.Fatalf("auto should use receive API, got path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[]}`))
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailAccountTest(context.Background(), RpaDesignerEmailAccountTestInput{
		Account: map[string]interface{}{
			"email":            "signup@example.com",
			"checkMethod":      "auto",
			"receiveUrl":       server.URL + "/receive",
			"graphAccessToken": "graph-token",
			"graphBaseUrl":     server.URL,
		},
	})
	if err != nil {
		t.Fatalf("test account: %v", err)
	}
	if result == nil || !result.OK || result.Method != "api" {
		t.Fatalf("unexpected auto priority result: %#v", result)
	}
}

func TestRpaDesignerEmailAccountTestAutoPrefersOutlookRESTOverGraph(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2.0/me/mailfolders/INBOX/messages" {
			t.Fatalf("auto should use Outlook REST before Graph, got path %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer outlook-token" {
			t.Fatalf("missing outlook authorization header: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"value":[]}`))
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailAccountTest(context.Background(), RpaDesignerEmailAccountTestInput{
		Account: map[string]interface{}{
			"email":              "signup@example.com",
			"checkMethod":        "auto",
			"outlookAccessToken": "outlook-token",
			"outlookBaseUrl":     server.URL + "/api/v2.0",
			"graphAccessToken":   "graph-token",
			"graphBaseUrl":       server.URL,
		},
	})
	if err != nil {
		t.Fatalf("test account: %v", err)
	}
	if result == nil || !result.OK || result.Method != "outlook" {
		t.Fatalf("unexpected auto outlook priority result: %#v", result)
	}
}

func TestRpaDesignerExtractEmailCodeUsesLatestDatedMessage(t *testing.T) {
	code, message := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{
			map[string]any{"receivedAt": "2026-07-30T10:00:00Z", "body": "old code 111111"},
			map[string]any{"receivedAt": "2026-07-30T10:05:00Z", "body": "new code 222222"},
		},
	}, map[string]any{}, map[string]any{})
	if code != "222222" {
		t.Fatalf("expected latest code, got %q from %#v", code, message)
	}
}

func TestRpaDesignerExtractEmailCodeUsesLatestAlternateTimestamp(t *testing.T) {
	code, message := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{
			map[string]any{"created_at": "2026-07-30 10:00:00 +0000", "body": "old code 111111"},
			map[string]any{"internalDate": "2026-07-30 10:05:00 +0000", "body": "new code 222222"},
		},
	}, map[string]any{}, map[string]any{})
	if code != "222222" {
		t.Fatalf("expected latest code from alternate timestamps, got %q from %#v", code, message)
	}
}

func TestRpaDesignerExtractEmailCodeSupportsStructuredCodeFields(t *testing.T) {
	code, message := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{
			map[string]any{"receivedAt": "2026-07-30T10:00:00Z", "body": "old code 111111"},
			map[string]any{"receivedAt": "2026-07-30T10:05:00Z", "verification_code": float64(246810)},
		},
	}, map[string]any{}, map[string]any{})
	if code != "246810" {
		t.Fatalf("expected structured code field, got %q from %#v", code, message)
	}
}

func TestRpaDesignerExtractEmailCodeSupportsNestedDirectResponseCode(t *testing.T) {
	code, message := rpaDesignerExtractEmailCode(map[string]any{
		"data": map[string]any{"otp": "AB12CD"},
	}, map[string]any{}, map[string]any{})
	if code != "AB12CD" {
		t.Fatalf("expected nested direct response code, got %q from %#v", code, message)
	}
}

func TestRpaDesignerExtractVerificationCodePrefersFullCodeOverYear(t *testing.T) {
	code := rpaDesignerExtractVerificationCode("邮件时间：2026-07-30。请使用安全代码 483920 完成验证。", `\b([0-9]{4,8})\b`)
	if code != "483920" {
		t.Fatalf("expected full verification code instead of year, got %q", code)
	}
}

func TestRpaDesignerExtractVerificationCodeKeepsLabeledFourDigitCode(t *testing.T) {
	code := rpaDesignerExtractVerificationCode("邮件时间：2026-07-30。验证码：2468。", `\b([0-9]{4,8})\b`)
	if code != "2468" {
		t.Fatalf("expected labeled four-digit verification code, got %q", code)
	}
}

func TestRpaDesignerExtractVerificationCodeSupportsLabeledAlphaNumericCode(t *testing.T) {
	code := rpaDesignerExtractVerificationCode("SpaceXAI confirmation code: MZ5-FIJ", `\b([0-9]{4,8})\b`)
	if code != "MZ5-FIJ" {
		t.Fatalf("expected labeled alpha-numeric verification code, got %q", code)
	}
}

func TestRpaDesignerExtractEmailCodeFiltersBeforeBaseline(t *testing.T) {
	code, message := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{
			map[string]any{"receivedAt": "2026-07-30T10:00:00Z", "body": "old code 111111"},
			map[string]any{"receivedAt": "2026-07-30T10:05:00Z", "body": "new code 222222"},
		},
	}, map[string]any{"filterAfterTimestamp": "2026-07-30T10:03:00Z"}, map[string]any{})
	if code != "222222" {
		t.Fatalf("expected code after baseline, got %q from %#v", code, message)
	}
}

func TestRpaDesignerExtractEmailCodeFiltersTargetRecipient(t *testing.T) {
	code, message := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{
			map[string]any{
				"receivedAt": "2026-07-30T10:02:00Z",
				"toRecipients": []any{
					map[string]any{"emailAddress": map[string]any{"address": "other+trace-abc123@outlook.com"}},
				},
				"body": "wrong code 111111",
			},
			map[string]any{
				"receivedAt": "2026-07-30T10:01:00Z",
				"toRecipients": []any{
					map[string]any{"emailAddress": map[string]any{"address": "base.user+trace-abc123@outlook.com"}},
				},
				"body": "right code 222222",
			},
		},
	}, map[string]any{"targetEmail": "base.user+trace-abc123@outlook.com"}, map[string]any{})
	if code != "222222" {
		t.Fatalf("expected target recipient code, got %q from %#v", code, message)
	}
}

func TestRpaDesignerExtractEmailCodeSupportsMultipleSenderAndSubjectFilters(t *testing.T) {
	code, message := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{
			map[string]any{
				"receivedAt": "2026-07-30T10:02:00Z",
				"from":       map[string]any{"emailAddress": map[string]any{"address": "updates@example.com"}},
				"subject":    "欢迎",
				"body":       "wrong code 111111",
			},
			map[string]any{
				"receivedAt": "2026-07-30T10:01:00Z",
				"from":       map[string]any{"emailAddress": map[string]any{"address": "noreply@x.ai"}},
				"subject":    "验证您的邮箱",
				"body":       "right code 222222",
			},
		},
	}, map[string]any{
		"sender":         "security@example.com,noreply@x.ai",
		"subjectKeyword": "登录；验证",
	}, map[string]any{})
	if code != "222222" {
		t.Fatalf("expected code matched by multi filters, got %q from %#v", code, message)
	}
}

func TestRpaDesignerExtractEmailCodeSupportsArrayFilters(t *testing.T) {
	code, message := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{
			map[string]any{
				"receivedAt": "2026-07-30T10:01:00Z",
				"from":       map[string]any{"emailAddress": map[string]any{"address": "noreply@x.ai"}},
				"subject":    "Your verification code",
				"body":       "code 333444",
			},
		},
	}, map[string]any{
		"senderFilters":  []any{"security@example.com", "noreply@x.ai"},
		"subjectFilters": []any{"reset", "verification"},
	}, map[string]any{})
	if code != "333444" {
		t.Fatalf("expected code matched by array filters, got %q from %#v", code, message)
	}
}

func TestRpaDesignerReceiveCodeUsesGeneratedSessionTimeBaseline(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"receivedAt":"2026-07-30T09:59:00Z","body":"old code 111111"},{"receivedAt":"2026-07-30T10:01:00Z","body":"new code 222222"}]}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{}}
	generated := rpaDesignerEmailSessionOutput(map[string]any{}, runCtx, "signup", map[string]interface{}{
		"provider":   "api",
		"sessionKey": "signup",
		"address":    "signup@example.com",
		"email":      "signup@example.com",
		"createdAt":  "2026-07-30T10:00:00Z",
	}, "", true)
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"mode":              "receive-code",
		"sessionKey":        "signup",
		"receiveUrl":        server.URL,
		"receiveMethod":     "GET",
		"pollIntervalMs":    500,
		"timeoutMs":         1000,
		"emailTimeBufferMs": 0,
	}, runCtx, "api", "signup")
	if err != nil {
		t.Fatalf("receive code with generated baseline: %v", err)
	}
	if output["code"] != "222222" || output["variable:emailCode"] != "222222" {
		t.Fatalf("expected new code after generated baseline, got %#v", output)
	}
	session := anyMapFromAny(output["variable:__lastEmailSession"])
	if strings.TrimSpace(stringFromAny(session["filterAfterTimestamp"])) == "" {
		t.Fatalf("expected filterAfterTimestamp in session: %#v", session)
	}
}

func TestRpaDesignerEmailMessageTimeParsesRawDateHeader(t *testing.T) {
	receivedAt, ok := rpaDesignerEmailMessageTime(map[string]any{
		"raw": "Subject: Verify\r\nDate: Thu, 30 Jul 2026 10:05:00 +0000\r\nFrom: noreply@example.com\r\n\r\ncode 222222",
	})
	if !ok || receivedAt.UTC().Format(time.RFC3339) != "2026-07-30T10:05:00Z" {
		t.Fatalf("expected raw Date header timestamp, got %s ok=%v", receivedAt.UTC().Format(time.RFC3339), ok)
	}
}

func TestRpaDesignerEmailServiceTestCreateAndReceiveAPI(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/create" {
			_, _ = w.Write([]byte(`{"email":"temp@example.com","sessionId":"sid-1"}`))
			return
		}
		if r.URL.Query().Get("email") != "temp@example.com" {
			t.Fatalf("receive email placeholder was not rendered: %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"messages":[]}`))
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailServiceTest(context.Background(), RpaDesignerEmailServiceTestInput{
		Service: map[string]interface{}{
			"createUrl":  server.URL + "/create",
			"receiveUrl": server.URL + "/receive?email={{email}}&sid={{sessionId}}",
		},
	})
	if err != nil {
		t.Fatalf("test service: %v", err)
	}
	if result == nil || !result.OK || result.Email != "temp@example.com" || result.SessionID != "sid-1" {
		t.Fatalf("unexpected service test result: %#v", result)
	}
}

func TestRpaDesignerEmailNodeGenerateAPIFromAddressField(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"address":"signup@example.com","address_id":"addr-1"}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{Variables: map[string]interface{}{}}
	output, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":          "api",
		"createUrl":         server.URL,
		"createMethod":      "POST",
		"emailVariableName": "signupEmail",
	}, runCtx, "api", "signup")
	if err != nil {
		t.Fatalf("generate api email from address field: %v", err)
	}
	if output["address"] != "signup@example.com" || output["variable:signupEmail"] != "signup@example.com" {
		t.Fatalf("unexpected api generate output: %#v", output)
	}
	session := anyMapFromAny(output["variable:__lastEmailSession"])
	if session["sessionId"] != "addr-1" {
		t.Fatalf("expected address_id as session id, got %#v", session)
	}
}

func TestRpaDesignerEmailServiceTestCreateAPIFromNestedAddressField(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"address":"temp@example.com","addressId":"addr-2"}}`))
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailServiceTest(context.Background(), RpaDesignerEmailServiceTestInput{
		Service: map[string]interface{}{
			"createUrl": server.URL,
		},
	})
	if err != nil {
		t.Fatalf("test service with address response: %v", err)
	}
	if result == nil || !result.OK || result.Email != "temp@example.com" || result.SessionID != "addr-2" {
		t.Fatalf("unexpected service test result: %#v", result)
	}
}

func TestRpaDesignerCloudflareTempEmailGenerateAndReceiveCode(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-admin-auth"); got != "admin-secret" {
			t.Fatalf("missing admin auth: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/admin/new_address":
			_, _ = w.Write([]byte(`{"address":"signup@edu.example.com","id":"addr-1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/admin/mails":
			if r.URL.Query().Get("address") != "signup@edu.example.com" {
				t.Fatalf("unexpected list query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"mails":[{"id":"mail-1","address":"signup@edu.example.com","mail_from":"noreply@x.ai","subject":"验证您的邮箱","created_at":"` + rpaDesignerTestEmailTimestamp(time.Minute) + `","bodyPreview":"需要查看详情"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/admin/mails/mail-1":
			_, _ = w.Write([]byte(`{"mail":{"id":"mail-1","address":"signup@edu.example.com","mail_from":"noreply@x.ai","subject":"验证您的邮箱","body_html":"<p>验证码是 <b>246810</b></p>","created_at":"` + rpaDesignerTestEmailTimestamp(2*time.Minute) + `"}}`))
		default:
			t.Fatalf("unexpected cloudflare request: %s %s", r.Method, r.URL.String())
		}
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"cloudflareTempEmailJson": `{"preset":"cloudflare-temp-email","baseUrl":"` + server.URL + `","adminAuth":"admin-secret","domain":"edu.example.com","fetchDetails":true}`,
		},
	}
	generated, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":          "cloudflare-temp",
		"sessionKey":        "signup",
		"localPartPrefix":   "signup",
		"emailVariableName": "signupEmail",
	}, runCtx, "cloudflare-temp", "signup")
	if err != nil {
		t.Fatalf("generate cloudflare email: %v", err)
	}
	if generated["address"] != "signup@edu.example.com" {
		t.Fatalf("unexpected cloudflare generate output: %#v", generated)
	}
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider":         "cloudflare-temp",
		"sessionKey":       "signup",
		"sender":           "noreply@x.ai",
		"timeoutMs":        2000,
		"pollIntervalMs":   500,
		"codeVariableName": "signupCode",
	}, runCtx, "cloudflare-temp", "signup")
	if err != nil {
		t.Fatalf("receive cloudflare code: %v", err)
	}
	if output["code"] != "246810" || output["variable:signupCode"] != "246810" {
		t.Fatalf("unexpected cloudflare receive output: %#v", output)
	}
}

func TestRpaDesignerCloudflareTempEmailGenerateWithCustomRegisterPathAndBody(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || r.URL.Path != "/admin/register" {
			t.Fatalf("unexpected cloudflare register request: %s %s", r.Method, r.URL.String())
		}
		var payload map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode register payload: %v", err)
		}
		if payload["email"] != "signup@edu.example.com" || payload["source"] != "register" {
			t.Fatalf("custom register body was not rendered/merged: %#v", payload)
		}
		_, _ = w.Write([]byte(`{"data":{"email":"signup@edu.example.com","sessionId":"reg-1"}}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		Settings: map[string]interface{}{
			"cloudflareTempEmailJson": `{"preset":"cloudflare-temp-email","baseUrl":"` + server.URL + `","adminAuth":"admin-secret","domain":"edu.example.com","createPath":"/admin/register","createBody":"{\"email\":\"{{email}}\",\"source\":\"register\"}"}`,
		},
	}
	output, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":        "cloudflare-temp",
		"sessionKey":      "signup",
		"localPartPrefix": "signup",
	}, runCtx, "cloudflare-temp", "signup")
	if err != nil {
		t.Fatalf("generate cloudflare email with register path: %v", err)
	}
	if output["address"] != "signup@edu.example.com" {
		t.Fatalf("unexpected register output: %#v", output)
	}
	session := anyMapFromAny(output["variable:__lastEmailSession"])
	if session["sessionId"] != "reg-1" {
		t.Fatalf("expected register session id, got %#v", session)
	}
}

func TestRpaDesignerCloudflareTempEmailGenerateFallsBackToRegisterPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/admin/new_address":
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		case "/admin/register":
			_, _ = w.Write([]byte(`{"address":"fallback@edu.example.com","id":"fallback-1"}`))
		default:
			t.Fatalf("unexpected cloudflare fallback request: %s", r.URL.String())
		}
	}))
	defer server.Close()

	address, sessionID, err := rpaDesignerCloudflareTempEmailCreate(context.Background(), map[string]any{
		"preset":          "cloudflare-temp-email",
		"baseUrl":         server.URL,
		"adminAuth":       "admin-secret",
		"domain":          "edu.example.com",
		"localPartPrefix": "fallback",
	})
	if err != nil {
		t.Fatalf("generate cloudflare email with fallback path: %v", err)
	}
	if address != "fallback@edu.example.com" || sessionID != "fallback-1" {
		t.Fatalf("unexpected fallback result: address=%s sessionID=%s", address, sessionID)
	}
}

func TestRpaDesignerCloudflareReceiveIgnoresStaleGraphCheckMethod(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/admin/new_address":
			_, _ = w.Write([]byte(`{"address":"signup@edu.example.com","id":"addr-1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/admin/mails":
			_, _ = w.Write([]byte(`{"mails":[{"id":"mail-1","address":"signup@edu.example.com","mail_from":"noreply@x.ai","subject":"验证","bodyPreview":"code 246810","created_at":"` + rpaDesignerTestEmailTimestamp(time.Minute) + `"}]}`))
		default:
			t.Fatalf("unexpected cloudflare request: %s %s", r.Method, r.URL.String())
		}
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables: map[string]interface{}{},
		Settings: map[string]interface{}{
			"cloudflareTempEmailJson": `{"preset":"cloudflare-temp-email","baseUrl":"` + server.URL + `","adminAuth":"admin-secret","domain":"edu.example.com"}`,
		},
	}
	generated, err := app.rpaDesignerRunEmailGenerate(context.Background(), map[string]any{
		"provider":        "cloudflare-temp",
		"sessionKey":      "signup",
		"localPartPrefix": "signup",
	}, runCtx, "cloudflare-temp", "signup")
	if err != nil {
		t.Fatalf("generate cloudflare email: %v", err)
	}
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider":       "cloudflare-temp",
		"sessionKey":     "signup",
		"checkMethod":    "graph",
		"timeoutMs":      2000,
		"pollIntervalMs": 500,
	}, runCtx, "cloudflare-temp", "signup")
	if err != nil {
		t.Fatalf("receive cloudflare code with stale graph method: %v", err)
	}
	session := anyMapFromAny(output["variable:__lastEmailSession"])
	if output["code"] != "246810" || session["requestedCheckMethod"] != "graph" || session["effectiveCheckMethod"] != "api" {
		t.Fatalf("cloudflare receive did not override stale check method: output=%#v session=%#v", output, session)
	}
}

func TestRpaDesignerEmailServiceTestWithCloudflarePreset(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-admin-auth"); got != "admin-secret" {
			t.Fatalf("missing admin auth: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/admin/new_address":
			_, _ = w.Write([]byte(`{"address":"probe@edu.example.com","id":"addr-2"}`))
		case "/admin/mails":
			_, _ = w.Write([]byte(`{"mails":[]}`))
		default:
			t.Fatalf("unexpected cloudflare service request: %s", r.URL.String())
		}
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailServiceTest(context.Background(), RpaDesignerEmailServiceTestInput{
		Service: map[string]interface{}{
			"preset":    "cloudflare-temp-email",
			"baseUrl":   server.URL,
			"adminAuth": "admin-secret",
			"domain":    "edu.example.com",
		},
	})
	if err != nil {
		t.Fatalf("test cloudflare service: %v", err)
	}
	if result == nil || !result.OK || result.Method != "cloudflare-temp" || result.Email != "probe@edu.example.com" {
		t.Fatalf("unexpected cloudflare service test result: %#v", result)
	}
}

func TestRpaDesignerEmailServiceTestWithCloudflareCustomRegisterPath(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("x-admin-auth"); got != "admin-secret" {
			t.Fatalf("missing admin auth: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/admin/register":
			var payload map[string]interface{}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatalf("decode register payload: %v", err)
			}
			if payload["email"] != "probe@edu.example.com" || payload["source"] != "settings-test" {
				t.Fatalf("unexpected register payload: %#v", payload)
			}
			_, _ = w.Write([]byte(`{"data":{"address":"probe@edu.example.com","addressId":"addr-settings"}}`))
		case "/admin/mails":
			if r.URL.Query().Get("address") != "probe@edu.example.com" {
				t.Fatalf("unexpected mails query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"mails":[]}`))
		default:
			t.Fatalf("unexpected cloudflare service request: %s", r.URL.String())
		}
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailServiceTest(context.Background(), RpaDesignerEmailServiceTestInput{
		Service: map[string]interface{}{
			"preset":          "cloudflare-temp-email",
			"baseUrl":         server.URL,
			"adminAuth":       "admin-secret",
			"domain":          "edu.example.com",
			"localPartPrefix": "probe",
			"createPath":      "/admin/register",
			"createBody":      `{"email":"{{email}}","source":"settings-test"}`,
		},
	})
	if err != nil {
		t.Fatalf("test cloudflare service with register path: %v", err)
	}
	if result == nil || !result.OK || result.Method != "cloudflare-temp" || result.Email != "probe@edu.example.com" || result.SessionID != "addr-settings" {
		t.Fatalf("unexpected cloudflare register service result: %#v", result)
	}
}

func TestRpaDesignerEmailNodeReceiveCodeFromGraph(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer graph-token" {
			t.Fatalf("missing graph authorization header: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"value":[{"id":"m1","from":{"emailAddress":{"name":"X","address":"noreply@x.ai"}},"subject":"验证您的邮箱","receivedDateTime":"2026-07-30T10:05:00Z","body":{"contentType":"html","content":"<p>您的验证码是 <b>739201</b></p>"}}]}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[{"email":"signup@example.com","enabled":true,"checkMethod":"graph","graphAccessToken":"graph-token","graphBaseUrl":"` + server.URL + `"}]`,
		},
	}
	generated := rpaDesignerEmailSessionOutput(map[string]any{}, runCtx, "signup", map[string]interface{}{
		"provider":   "outlook-pool",
		"sessionKey": "signup",
		"address":    "signup@example.com",
		"email":      "signup@example.com",
		"accountId":  "signup@example.com",
	}, "", true)
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider":         "outlook-pool",
		"sessionKey":       "signup",
		"checkMethod":      "graph",
		"sender":           "noreply@x.ai",
		"codeVariableName": "signupCode",
		"timeoutMs":        2000,
		"pollIntervalMs":   500,
	}, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("receive graph code: %v", err)
	}
	if output["code"] != "739201" || output["variable:signupCode"] != "739201" {
		t.Fatalf("unexpected graph receive output: %#v", output)
	}
}

func TestRpaDesignerEmailNodeReceiveCodeFromOutlookREST(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2.0/me/mailfolders/INBOX/messages" {
			t.Fatalf("unexpected outlook messages path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer outlook-token" {
			t.Fatalf("missing outlook authorization header: %q", got)
		}
		if r.URL.Query().Get("$top") == "" || r.URL.Query().Get("$orderby") == "" {
			t.Fatalf("expected outlook query params, got %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"value":[{"Id":"m1","From":{"EmailAddress":{"Name":"X","Address":"noreply@x.ai"}},"Subject":"验证您的邮箱","ReceivedDateTime":"2026-07-30T10:05:00Z","BodyPreview":"您的验证码是 135790","Body":{"ContentType":"HTML","Content":"<p>验证码 <b>135790</b></p>"},"ToRecipients":[{"EmailAddress":{"Address":"signup@example.com"}}]}]}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[{"email":"signup@example.com","enabled":true,"checkMethod":"outlook","outlookAccessToken":"outlook-token","outlookBaseUrl":"` + server.URL + `/api/v2.0"}]`,
		},
	}
	generated := rpaDesignerEmailSessionOutput(map[string]any{}, runCtx, "signup", map[string]interface{}{
		"provider":   "outlook-pool",
		"sessionKey": "signup",
		"address":    "signup@example.com",
		"email":      "signup@example.com",
		"accountId":  "signup@example.com",
		"createdAt":  "2026-07-30T10:00:00Z",
	}, "", true)
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider":         "outlook-pool",
		"sessionKey":       "signup",
		"checkMethod":      "auto",
		"sender":           "noreply@x.ai",
		"codeVariableName": "signupCode",
		"timeoutMs":        2000,
		"pollIntervalMs":   500,
	}, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("receive outlook code: %v", err)
	}
	if output["code"] != "135790" || output["variable:signupCode"] != "135790" {
		t.Fatalf("unexpected outlook receive output: %#v", output)
	}
}

func TestRpaDesignerEmailNodeAutoPrefersOutlookRESTOverGraph(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2.0/me/mailfolders/INBOX/messages" {
			t.Fatalf("auto should use Outlook REST before Graph, got path %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer outlook-token" {
			t.Fatalf("missing outlook authorization header: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"value":[{"Id":"m1","From":{"EmailAddress":{"Address":"noreply@x.ai"}},"Subject":"验证","ReceivedDateTime":"2026-07-30T10:05:00Z","BodyPreview":"code 975310","ToRecipients":[{"EmailAddress":{"Address":"signup@example.com"}}]}]}`))
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[{"email":"signup@example.com","enabled":true,"checkMethod":"auto","outlookAccessToken":"outlook-token","outlookBaseUrl":"` + server.URL + `/api/v2.0","graphAccessToken":"graph-token","graphBaseUrl":"` + server.URL + `"}]`,
		},
	}
	generated := rpaDesignerEmailSessionOutput(map[string]any{}, runCtx, "signup", map[string]interface{}{
		"provider":   "outlook-pool",
		"sessionKey": "signup",
		"address":    "signup@example.com",
		"email":      "signup@example.com",
		"accountId":  "signup@example.com",
		"createdAt":  "2026-07-30T10:00:00Z",
	}, "", true)
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider":       "outlook-pool",
		"sessionKey":     "signup",
		"checkMethod":    "auto",
		"timeoutMs":      2000,
		"pollIntervalMs": 500,
	}, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("receive outlook code: %v", err)
	}
	if output["code"] != "975310" || output["effectiveCheckMethod"] != "outlook" {
		t.Fatalf("unexpected auto outlook receive output: %#v", output)
	}
}

func TestRpaDesignerEmailAccountTestWithOutlookREST(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2.0/me/mailfolders/INBOX/messages" {
			t.Fatalf("unexpected outlook messages path: %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer outlook-token" {
			t.Fatalf("missing outlook authorization header: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"value":[]}`))
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailAccountTest(context.Background(), RpaDesignerEmailAccountTestInput{
		Account: map[string]interface{}{
			"email":              "signup@example.com",
			"checkMethod":        "outlook",
			"outlookAccessToken": "outlook-token",
			"outlookBaseUrl":     server.URL + "/api/v2.0",
		},
	})
	if err != nil {
		t.Fatalf("test outlook account: %v", err)
	}
	if result == nil || !result.OK || result.Method != "outlook" {
		t.Fatalf("unexpected outlook test result: %#v", result)
	}
}

func TestRpaDesignerEmailAccountTestWithGraph(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer graph-token" {
			t.Fatalf("missing graph authorization header: %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"value":[]}`))
	}))
	defer server.Close()

	result, err := app.RpaDesignerEmailAccountTest(context.Background(), RpaDesignerEmailAccountTestInput{
		Account: map[string]interface{}{
			"email":            "signup@example.com",
			"checkMethod":      "graph",
			"graphAccessToken": "graph-token",
			"graphBaseUrl":     server.URL,
		},
	})
	if err != nil {
		t.Fatalf("test graph account: %v", err)
	}
	if result == nil || !result.OK || result.Method != "graph" {
		t.Fatalf("unexpected graph test result: %#v", result)
	}
}

func TestRpaDesignerEmailNodeReceiveCodeFromGraphRefreshToken(t *testing.T) {
	app := &App{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			if err := r.ParseForm(); err != nil {
				t.Fatalf("parse token form: %v", err)
			}
			if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "refresh-1" || r.Form.Get("client_id") != "client-1" {
				t.Fatalf("unexpected token form: %v", r.Form)
			}
			_, _ = w.Write([]byte(`{"access_token":"fresh-token"}`))
		default:
			if got := r.Header.Get("Authorization"); got != "Bearer fresh-token" {
				t.Fatalf("missing refreshed graph authorization header: %q", got)
			}
			_, _ = w.Write([]byte(`{"value":[{"id":"m2","from":{"emailAddress":{"address":"noreply@x.ai"}},"subject":"验证","receivedDateTime":"2026-07-30T10:05:00Z","bodyPreview":"code 135790"}]}`))
		}
	}))
	defer server.Close()

	runCtx := &rpaDesignerRunContext{
		Variables:  map[string]interface{}{},
		LastOutput: map[string]interface{}{},
		Settings: map[string]interface{}{
			"emailAccountPoolJson": `[{"email":"signup@example.com","enabled":true,"checkMethod":"graph","graphRefreshToken":"refresh-1","graphClientId":"client-1","graphTokenUrl":"` + server.URL + `/token","graphBaseUrl":"` + server.URL + `"}]`,
		},
	}
	generated := rpaDesignerEmailSessionOutput(map[string]any{}, runCtx, "signup", map[string]interface{}{
		"provider":   "outlook-pool",
		"sessionKey": "signup",
		"address":    "signup@example.com",
		"email":      "signup@example.com",
		"accountId":  "signup@example.com",
	}, "", true)
	rpaDesignerApplyNodeOutput(runCtx, generated, "success")

	output, err := app.rpaDesignerRunEmailReceiveCode(context.Background(), map[string]any{
		"provider":       "outlook-pool",
		"sessionKey":     "signup",
		"checkMethod":    "graph",
		"sender":         "noreply@x.ai",
		"timeoutMs":      2000,
		"pollIntervalMs": 500,
	}, runCtx, "outlook-pool", "signup")
	if err != nil {
		t.Fatalf("receive graph refresh code: %v", err)
	}
	if output["code"] != "135790" {
		t.Fatalf("unexpected graph refresh receive output: %#v", output)
	}
}

func TestRpaDesignerEmailCodeFromMIMEQuotedPrintableHTML(t *testing.T) {
	raw := "Subject: =?UTF-8?B?6aqM6K+B5oKo55qE6YKu566x?=\r\n" +
		"From: X <noreply@x.ai>\r\n" +
		"Content-Type: text/html; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n\r\n" +
		"<html><body><p>=E6=82=A8=E7=9A=84=E9=AA=8C=E8=AF=81=E7=A0=81=E6=98=AF <b>864209</b></p></body></html>"
	code, _ := rpaDesignerExtractEmailCode(map[string]any{
		"messages": []any{map[string]any{"raw": raw, "receivedAt": "2026-07-30T10:05:00Z"}},
	}, map[string]any{"sender": "noreply@x.ai"}, map[string]any{})
	if code != "864209" {
		t.Fatalf("expected code from quoted-printable html, got %q", code)
	}
}
