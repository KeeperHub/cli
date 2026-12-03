package cmdutil

import (
	"bytes"
	"testing"

	keeperhub "github.com/keeperhub/keeperhub-go"
	"github.com/stretchr/testify/assert"
)

func TestAPIClientOptions(t *testing.T) {
	var errOut bytes.Buffer

	opts := apiClientOptions(keeperhub.ClientOptions{Host: "app.example.com"}, "1.2.3", &errOut)

	assert.Equal(t, "app.example.com", opts.Host)
	assert.Equal(t, "kh/1.2.3", opts.UserAgent)
	assert.Negative(t, opts.ResponseHeaderTimeout, "the CLI waits for slow on-chain answers without a header limit")
	assert.Equal(t, map[string]string{"KH-CLI-Version": "1.2.3"}, opts.Headers)
	assert.Equal(t, []string{"KH-CLI-Version"}, opts.RedirectSafeHeaders)
	assert.NotNil(t, opts.OnResponse)
	assert.NotNil(t, opts.OnRetryWait)
}

func TestAPIClientOptions_NoHooksWithoutErrOut(t *testing.T) {
	opts := apiClientOptions(keeperhub.ClientOptions{}, "1.2.3", nil)

	assert.Nil(t, opts.OnResponse)
	assert.Nil(t, opts.OnRetryWait)
}
