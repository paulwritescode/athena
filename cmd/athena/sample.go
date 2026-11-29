package main

import (
	"context"

	"athena-erp/internal/sample"
	"athena-erp/internal/server"
	"athena-erp/internal/workspace"
)

// applySample fills a freshly created Workspace with a sample company
// through the kernel's save paths, as setNewLogo opens the kernel.
func applySample(ctx context.Context, s *sample.Sample, result workspace.CreateResult, driver, serverURL string) (sample.Report, error) {
	endpoint, err := workspace.ParseEndpoint(driver, serverURL, result.Manifest.Database.Name)
	if err != nil {
		return sample.Report{}, err
	}
	svc := &server.Workspace{ID: result.Manifest.ID, Name: result.Manifest.Name, Slug: result.Manifest.Slug, Root: result.Root}
	k, err := server.OpenKernel(ctx, endpoint, svc)
	if err != nil {
		return sample.Report{}, err
	}
	defer func() { _ = k.Close() }()
	return sample.Apply(ctx, k, s)
}
