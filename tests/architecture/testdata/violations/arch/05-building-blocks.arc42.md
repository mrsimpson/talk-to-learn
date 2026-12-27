# Building Block View

A fixture with deliberate violations for the architecture test. The diagram draws one arrow that the
model does not have (gamma to alpha) and leaves out the ones it has.

```arc42
:::diagram
id: fixture-diagram
view: building-block
notation: mermaid
aliases: bb_alpha=bb-alpha, bb_beta=bb-beta, bb_gamma=bb-gamma
:::
```

```mermaid
flowchart LR
    bb_gamma -.->|if-alpha| bb_alpha
    bb_beta -->|if-alpha| bb_alpha
```

## Alpha

Owns the contracts of the fixture.

```arc42
:::building-block
id: bb-alpha
title: Alpha
path: alpha
:::
```

### Alpha interface

A clean contract.

```arc42
:::interface
id: if-alpha
title: Alpha interface
path: alpha/port
provider: bb-alpha
:::
```

### Alpha twin interface

Shares the path of another contract. Violation.

```arc42
:::interface
id: if-alpha-twin
title: Alpha twin interface
path: alpha/port
provider: bb-alpha
:::
```

### Alpha logic interface

A contract with behavior and state. Two violations.

```arc42
:::interface
id: if-alpha-logic
title: Alpha logic interface
path: alpha/logic
provider: bb-alpha
:::
```

### Alpha secret interface

Internal to alpha.

```arc42
:::interface
id: if-alpha-secret
title: Alpha secret interface
path: alpha/secret
provider: bb-alpha
x-visibility: internal
:::
```

### Alpha wire format

The format of an outside partner.

```arc42
:::interface
id: if-alpha-wire
title: Alpha wire format
path: alpha/wire.go
provider: bb-alpha
:::
```

## Beta

Uses the inside of alpha, keeps a relation alive with a blank import, declares three relations that go
around an encapsulation, and realizes something it does not require. Six violations.

```arc42
:::building-block
id: bb-beta
title: Beta
path: beta
requires: if-alpha, if-alpha-secret, if-alpha-wire, bb-one
x-realizes: if-alpha-logic
:::
```

### Beta interface

Its path lies outside its provider, on the path of gamma. Two violations.

```arc42
:::interface
id: if-beta
title: Beta interface
path: gamma
provider: bb-beta
:::
```

## Gamma

Uses two contracts of alpha without requiring them, one of them internal. Two violations.

```arc42
:::building-block
id: bb-gamma
title: Gamma
path: gamma
:::
```

## Delta

Delta has no path. Violation.

```arc42
:::building-block
id: bb-delta
title: Delta
:::
```

## Omega

A parent that uses its child, which is allowed.

```arc42
:::building-block
id: bb-omega
title: Omega
path: omega
:::
```

### Bad interface

Its path is a provider that is not pure, and it names a realizer that is no child. Violation.

```arc42
:::interface
id: if-bad
title: Bad interface
path: omega
provider: bb-omega
x-realized-by: bb-alpha
:::
```

### One

Encapsulated by omega.

```arc42
:::building-block
id: bb-one
title: One
path: omega/one
parent: bb-omega
:::
```

### Two

Uses its sibling without requiring it. Violation.

```arc42
:::building-block
id: bb-two
title: Two
path: omega/two
parent: bb-omega
:::
```

## Later

Planned, but it has code and the code uses a contract. Two violations.

```arc42
:::building-block
id: bb-later
title: Later
path: later
x-status: planned
:::
```

## Impure

Its interface is its own package although it is not pure. Violation.

```arc42
:::building-block
id: bb-impure
title: Impure
path: impure
:::
```

### Impure interface

The package of a block with I/O is no contract.

```arc42
:::interface
id: if-impure
title: Impure interface
path: impure
provider: bb-impure
:::
```

## Pure

Imports a third-party package. Violation.

```arc42
:::building-block
id: bb-pure
title: Pure
path: pure
technology: Go (pure)
:::
```

## Helper

Names two users: friend, which is fine, and gamma, which does not require it. It is not pure and it
requires something. Three violations.

```arc42
:::building-block
id: bb-helper
title: Helper
path: helper
requires: bb-pure
x-used-by: bb-friend, bb-gamma
:::
```

## Friend

The named user.

```arc42
:::building-block
id: bb-friend
title: Friend
path: friend
requires: bb-helper
:::
```

## Stranger

Requires and uses the helper without being named. Two violations.

```arc42
:::building-block
id: bb-stranger
title: Stranger
path: stranger
requires: bb-helper
:::
```
