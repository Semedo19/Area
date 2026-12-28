package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"area/server/internal/auth"
)

// The confirmation of the accounts (ADR 0030), through the API.

const resendPath = "/api/auth/confirm/resend"

func resendBody(address string) string {
	body, _ := json.Marshal(map[string]string{"email": address})
	return string(body)
}

func TestAnAccountLogsInOnlyOnceConfirmed(t *testing.T) {
	c := newClient(t)
	c.registerUnconfirmed(email, password)

	for _, path := range []string{"/api/auth/token", "/api/auth/session"} {
		recorder := c.do(http.MethodPost, path, credentials(email, password), "Origin", webOrigin)
		wantAPIError(t, recorder, http.StatusForbidden, "account_not_confirmed")
		if cookies := recorder.Result().Cookies(); len(cookies) != 0 {
			t.Fatalf("%s: cookies %v set for an account not confirmed", path, cookies)
		}
	}

	if got := c.confirm(mailbox.LastTo(t, email).Token, password); got.Code != http.StatusNoContent {
		t.Fatalf("confirm: status = %d, want 204: %s", got.Code, got.Body)
	}
	c.mobileLogin(email, password)
	c.webLogin(email, password)
}

func TestAWrongPasswordDoesNotConfirm(t *testing.T) {
	c := newClient(t)
	c.registerUnconfirmed(email, password)
	token := mailbox.LastTo(t, email).Token

	wantAPIError(t, c.confirm(token, "wrong horse battery"), http.StatusUnauthorized, "invalid_credentials")
	wantAPIError(t, c.confirm(token, ""), http.StatusUnauthorized, "invalid_credentials")

	if got := c.confirm(token, password); got.Code != http.StatusNoContent {
		t.Fatalf("confirm with the right password: status = %d, want 204: %s", got.Code, got.Body)
	}
}

func TestAConfirmationLinkIsRefusedTheSecondTime(t *testing.T) {
	c := newClient(t)
	c.register(email, password)

	wantAPIError(t, c.confirm(mailbox.LastTo(t, email).Token, password), http.StatusBadRequest, "invalid_confirmation_token")
	wantAPIError(t, c.confirm("not-a-token", password), http.StatusBadRequest, "invalid_confirmation_token")
}

func TestResendAnswersTheSameWhateverTheAccount(t *testing.T) {
	c := newClient(t)
	c.register("confirmed@example.com", password)
	c.registerUnconfirmed(email, password)
	first := mailbox.LastTo(t, email).Token

	for _, address := range []string{email, "confirmed@example.com", "nobody@example.com", "not an address"} {
		recorder := c.do(http.MethodPost, resendPath, resendBody(address))
		if recorder.Code != http.StatusNoContent || recorder.Body.Len() != 0 {
			t.Fatalf("%s: status = %d, body %q, want 204 without body", address, recorder.Code, recorder.Body)
		}
	}

	wantAPIError(t, c.confirm(first, password), http.StatusBadRequest, "invalid_confirmation_token")
	if got := c.confirm(mailbox.LastTo(t, email).Token, password); got.Code != http.StatusNoContent {
		t.Fatalf("confirm with the new link: status = %d, want 204: %s", got.Code, got.Body)
	}
}

func TestResendRefusesABodyOutsideTheContract(t *testing.T) {
	wantAPIError(t, newClient(t).do(http.MethodPost, resendPath, "{"), http.StatusBadRequest, "invalid_request")
}

func TestTheEmailFollowsAcceptLanguage(t *testing.T) {
	c := newClient(t)
	c.registerUnconfirmed(email, password)
	if got := mailbox.LastTo(t, email).Language; got != auth.French {
		t.Fatalf("without the header: %q, want French", got)
	}

	client := 0
	for header, want := range map[string]auth.Language{
		"en":                              auth.English,
		"en-GB,en;q=0.9":                  auth.English,
		"fr-CA":                           auth.French,
		"de,en;q=0.5,fr;q=0.4":            auth.English,
		"en;q=0.2,fr;q=0.9":               auth.French,
		"de":                              auth.French,
		"*":                               auth.French,
		"not a language; q=high,,,\u00e9": auth.French,
	} {
		t.Run(header, func(t *testing.T) {
			// Its own address: a single one could not send every e-mail.
			client++
			for _, request := range [][2]string{
				{"/api/auth/register", credentials(email, password)},
				{resendPath, resendBody(email)},
			} {
				sent := mailbox.Count()
				if got := c.from(address(client), http.MethodPost, request[0], request[1], "Accept-Language", header); got.Code >= http.StatusBadRequest {
					t.Fatalf("%s: status = %d: %s", request[0], got.Code, got.Body)
				}
				if got := mailbox.LastTo(t, email).Language; mailbox.Count() != sent+1 || got != want {
					t.Fatalf("%s: e-mail in %q, want one more, in %q", request[0], got, want)
				}
			}
		})
	}
}
