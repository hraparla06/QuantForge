# 0001 Go-owned process boundaries

Use one Go module with API and worker binaries as the system grows. Use managed C++ and Python subprocesses with versioned file contracts. Keep canonical mutations in Go and validate outputs before publication.

cgo reduces serialization and process startup costs while sharing the caller's address space and failure domain. gRPC adds network transport, deployment and service lifecycle. Revisit the boundary after measuring the cost of the local worker protocol.
