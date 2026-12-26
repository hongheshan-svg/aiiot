// Package cluster holds the failure drills of a cluster: they start the one of
// deploy/cluster with Docker, break parts of it and check what still holds. They
// take minutes and need Docker, so they are built only with the tag "cluster":
//
//	go test -tags cluster -count=1 -v -timeout 30m ./test/cluster
//
// The cluster is removed afterwards, unless AIIOT_CLUSTER_KEEP=1. See
// docs/cluster.md.
package cluster
