package handler_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/nguyenthanhthuc2000/mini-commerce-microservices/services/inventory-service/internal/handler"
)

var ginParam = regexp.MustCompile(`:([A-Za-z]+)`)

// The spec at the root of the service documents exactly the routes the router serves.
func TestOpenAPISpecMatchesRoutes(t *testing.T) {
	raw, err := os.ReadFile("../../openapi.yaml")
	require.NoError(t, err)
	var spec struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &spec))

	var documented []string
	for path, item := range spec.Paths {
		for method := range item {
			switch method {
			case "get", "put", "post", "delete", "patch", "head", "options":
				documented = append(documented, strings.ToUpper(method)+" "+path)
			}
		}
	}

	var served []string
	for _, route := range handler.NewRouter(nil, nil, nil).Routes() {
		served = append(served, route.Method+" "+ginParam.ReplaceAllString(route.Path, "{$1}"))
	}

	slices.Sort(documented)
	slices.Sort(served)
	require.Equal(t, served, documented, "update openapi.yaml and docs/api-contracts.md together with the routes")
}
