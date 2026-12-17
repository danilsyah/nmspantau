---
name: Backend Go Standards
description: Production-grade Go patterns, HTTP standard library routing, context propagation, and error handling.
requires: go
---

# Go Backend Architecture & REST Standards

## Core Principles
1. **Standard Library First**: Prefer `net/http` with Go 1.22+ method matching (`mux.Handle("GET /api/v1/resource/{id}", ...)`). Avoid heavyweight web frameworks where stdlib is sufficient.
2. **Context Propagation**: Always pass `r.Context()` to database calls, external HTTP calls, and long-running routines (`pool.QueryRow(r.Context(), ...)`).
3. **Explicit Error Wrapping**: Return descriptive error context with `%w` for error wrapping:
   ```go
   if err != nil {
       return fmt.Errorf("failed to load user %s: %w", userID, err)
   }
   ```
4. **JSON Streaming & Response Helpers**:
   ```go
   func writeJSON(w http.ResponseWriter, status int, data any) {
       w.Header().Set("Content-Type", "application/json")
       w.WriteHeader(status)
       _ = json.NewEncoder(w).Encode(data)
   }
   ```
5. **No Premature Abstractions**: Avoid interfaces that only have a single implementation. Create interfaces only when mocking in tests or switching providers.
