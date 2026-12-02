# Cryptographic requirements

Mandatory participants must be enforced by the cryptographic access structure used during distributed key generation, not only by application authorization.

For example, `owner AND 1-of(limits, manager)` is not equivalent to an ordinary `2-of-3` threshold with an application-side owner check. If the backend cannot express the required access structure through its public API, the implementation must not claim that property.

A negative cryptographic test must give the backend only the `limits` and `manager` key materials, bypass application access checks, and prove that a valid signature cannot be produced. Application rejection alone does not establish this guarantee.
