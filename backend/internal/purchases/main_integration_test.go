//go:build integration

package purchases_test

import (
	"os"
	"testing"

	"project-logistic/backend/internal/testutil/mariadbtest"
)

func TestMain(m *testing.M) {
	os.Exit(mariadbtest.Main(m))
}
