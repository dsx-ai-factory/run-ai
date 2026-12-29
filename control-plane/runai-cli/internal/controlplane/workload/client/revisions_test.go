/*
 * SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
 * SPDX-License-Identifier: Apache-2.0
 */

package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Revisions Client", func() {
	var (
		server        *httptest.Server
		requestedPath string
	)

	revisionJSON := func(name string, createdAt time.Time) string {
		return fmt.Sprintf(`{"name":%q,"createdAt":%q}`, name, createdAt.Format(time.RFC3339))
	}

	serve := func(status int, body string) {
		server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestedPath = r.URL.Path
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	}

	AfterEach(func() {
		if server != nil {
			server.Close()
			server = nil
		}
	})

	newClient := func() *BackendWorkloadRevisionsClient {
		revisionsClient, err := NewBackendWorkloadRevisionsClient(server.URL, "token")
		Expect(err).NotTo(HaveOccurred())
		return revisionsClient
	}

	It("returns revisions newest first and applies the limit", func() {
		base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		serve(http.StatusOK, fmt.Sprintf(`{"revisions":[%s,%s,%s]}`,
			revisionJSON("rev-1", base),
			revisionJSON("rev-3", base.Add(2*time.Hour)),
			revisionJSON("rev-2", base.Add(time.Hour))))

		revisions, err := newClient().ListByLimit(context.Background(), "wid", 2)

		Expect(err).NotTo(HaveOccurred())
		Expect(revisions).To(HaveLen(2))
		Expect(revisions[0].Name).To(Equal("rev-3"))
		Expect(revisions[1].Name).To(Equal("rev-2"))
	})

	It("returns all revisions when there is no limit", func() {
		base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		serve(http.StatusOK, fmt.Sprintf(`{"revisions":[%s,%s]}`,
			revisionJSON("rev-1", base), revisionJSON("rev-2", base.Add(time.Hour))))

		revisions, err := newClient().ListByLimit(context.Background(), "wid", NoLimit)

		Expect(err).NotTo(HaveOccurred())
		Expect(revisions).To(HaveLen(2))
	})

	It("returns all revisions when the limit is larger than the number of revisions", func() {
		base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		serve(http.StatusOK, fmt.Sprintf(`{"revisions":[%s,%s]}`,
			revisionJSON("rev-1", base), revisionJSON("rev-2", base.Add(time.Hour))))

		revisions, err := newClient().ListByLimit(context.Background(), "wid", 50)

		Expect(err).NotTo(HaveOccurred())
		Expect(revisions).To(HaveLen(2))
		Expect(revisions[0].Name).To(Equal("rev-2"))
		Expect(revisions[1].Name).To(Equal("rev-1"))
	})

	It("returns no revisions when the limit is zero", func() {
		base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		serve(http.StatusOK, fmt.Sprintf(`{"revisions":[%s]}`, revisionJSON("rev-1", base)))

		revisions, err := newClient().ListByLimit(context.Background(), "wid", 0)

		Expect(err).NotTo(HaveOccurred())
		Expect(revisions).To(BeEmpty())
	})

	It("keeps the response order for revisions created at the same time", func() {
		base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		serve(http.StatusOK, fmt.Sprintf(`{"revisions":[%s,%s,%s,%s]}`,
			revisionJSON("same-a", base),
			revisionJSON("older", base.Add(-time.Hour)),
			revisionJSON("same-b", base),
			revisionJSON("same-c", base)))

		revisions, err := newClient().ListByLimit(context.Background(), "wid", NoLimit)

		Expect(err).NotTo(HaveOccurred())
		names := make([]string, 0, len(revisions))
		for _, revision := range revisions {
			names = append(names, revision.Name)
		}
		Expect(names).To(Equal([]string{"same-a", "same-b", "same-c", "older"}))
	})

	It("requests the revisions of the given workload", func() {
		serve(http.StatusOK, `{"revisions":[]}`)

		_, err := newClient().ListByLimit(context.Background(), "my-workload-id", 10)

		Expect(err).NotTo(HaveOccurred())
		Expect(requestedPath).To(Equal("/api/v1/workloads/inferences/my-workload-id/revisions"))
	})

	It("returns no revisions and no error when the cluster does not support them", func() {
		serve(http.StatusBadRequest, `{"code":400,"message":"Revisions APIs not supported in the cluster. Required minimum cluster version: 2.21.0"}`)

		revisions, err := newClient().ListByLimit(context.Background(), "wid", 10)

		Expect(err).NotTo(HaveOccurred())
		Expect(revisions).To(BeEmpty())
	})

	It("returns an unrelated 400 instead of hiding it", func() {
		serve(http.StatusBadRequest, `{"code":400,"message":"Missing tenant id"}`)

		revisions, err := newClient().ListByLimit(context.Background(), "wid", 10)

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("Missing tenant id"))
		Expect(revisions).To(BeEmpty())
	})

	It("returns a 400 whose body is not valid json", func() {
		serve(http.StatusBadRequest, `<html>bad request</html>`)

		revisions, err := newClient().ListByLimit(context.Background(), "wid", 10)

		Expect(err).To(HaveOccurred())
		Expect(revisions).To(BeEmpty())
	})

	It("returns a 400 json body without a message", func() {
		serve(http.StatusBadRequest, `{"code":400}`)

		revisions, err := newClient().ListByLimit(context.Background(), "wid", 10)

		Expect(err).To(HaveOccurred())
		Expect(revisions).To(BeEmpty())
	})

	It("returns an error when a successful response is malformed", func() {
		serve(http.StatusOK, `{"revisions": [`)

		revisions, err := newClient().ListByLimit(context.Background(), "wid", 10)

		Expect(err).To(HaveOccurred())
		Expect(revisions).To(BeEmpty())
	})

	It("returns other API errors", func() {
		serve(http.StatusInternalServerError, `{"code":500,"message":"boom"}`)

		revisions, err := newClient().ListByLimit(context.Background(), "wid", 10)

		Expect(err).To(HaveOccurred())
		Expect(revisions).To(BeEmpty())
	})
})
