package auth

import (
	"bufio"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRoundTrip(t *testing.T) {
	assert := assert.New(t)

	// NOTE: this escapes colons and slashes, which aren't strictly necessary
	testScopes := []string{
		"repo:com.example.record?action=all",
		"repo?action=all&collection=com.example.record&collection=com.example.other",
		"rpc:com.example.query?aud=did%3Aweb%3Aapi.example.com%23frag",
		"rpc?aud=did%3Aweb%3Aapi.example.com%23frag&lxm=com.example.query&lxm=com.example.procedure",
		"blob:image/*",
		"blob?accept=image%2Fpng&accept=image%2Fjpeg&maxSize=123",
		"account:email?manage=deactivate",
		"identity:handle?plc=rotation",
		"include:app.example.authBasics",
	}

	for _, scope := range testScopes {
		p, err := ParseScope(scope)
		assert.NoError(err)
		if err != nil {
			continue
		}
		assert.Equal(scope, p.Scope())
	}
}

func TestInteropPermissionValid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/permission_scopes_valid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		p, err := ParseScope(line)
		if err != nil {
			fmt.Println("BAD: " + line)
		}
		assert.NoError(err)
		if p != nil {
			assert.False(p.Scope() == "")
		}
	}
	assert.NoError(scanner.Err())
}

func TestInteropPermissionInvalid(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/permission_scopes_invalid.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseScope(line)
		if err == nil {
			fmt.Println("BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}

func TestInteropPermissionOther(t *testing.T) {
	assert := assert.New(t)
	file, err := os.Open("testdata/permission_scopes_other.txt")
	assert.NoError(err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		_, err := ParseScope(line)
		if err == nil {
			fmt.Println("BAD: " + line)
		}
		assert.Error(err)
	}
	assert.NoError(scanner.Err())
}
