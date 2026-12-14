package config

import "testing"

func TestCloudflareAnalyticsTokenDefaultsOnlyInProduction(t *testing.T) {
	t.Setenv("WECRATFS_ENV", "development")
	t.Setenv("WECRATFS_CF_ANALYTICS_TOKEN", "")
	if got := FromEnv().CloudflareAnalyticsToken; got != "" {
		t.Fatalf("development analytics token = %q, want empty", got)
	}

	t.Setenv("WECRATFS_ENV", "production")
	if got := FromEnv().CloudflareAnalyticsToken; got != "7e7ed33ecc854e72bab9730137cbcd1d" {
		t.Fatalf("production analytics token = %q, want 7e7ed33ecc854e72bab9730137cbcd1d", got)
	}

	t.Setenv("WECRATFS_CF_ANALYTICS_TOKEN", "off")
	if got := FromEnv().CloudflareAnalyticsToken; got != "" {
		t.Fatalf("disabled analytics token = %q, want empty", got)
	}
}
