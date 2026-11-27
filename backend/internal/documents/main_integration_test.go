//go:build integration

package documents_test

import (
	"os"
	"testing"

	"project-logistic/backend/internal/testutil/mariadbtest"
)

func TestMain(m *testing.M) {
	os.Exit(mariadbtest.Main(m))
}
