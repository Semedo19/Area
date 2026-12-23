package config

import (
	"fmt"

	"area/server/internal/secret"
)

// parseClientPair reads the id and the secret of an OAuth2 client at a
// service, from the variables idVar and secretVar. Both are optional, so
// that the services start without that service, but one without the other
// is refused. The error names the variables, never the secret.
func parseClientPair(lookup LookupFunc, idVar, secretVar string) (string, secret.Value, error) {
	id, hasID := read(lookup, idVar)
	clientSecret, hasSecret := read(lookup, secretVar)
	switch {
	case hasID && !hasSecret:
		return "", secret.Value{}, fmt.Errorf("%s is set, so %s must be set too", idVar, secretVar)
	case hasSecret && !hasID:
		return "", secret.Value{}, fmt.Errorf("%s is set, so %s must be set too", secretVar, idVar)
	}
	return id, secret.New(clientSecret), nil
}
