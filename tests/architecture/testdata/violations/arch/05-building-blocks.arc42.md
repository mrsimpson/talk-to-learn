# Building Block View

A fixture with deliberate violations for the architecture test. Building blocks own directories;
interfaces are contract files inside the package of their provider; a block may require another
block by name.

## Alpha

Alpha offers one contract file with two interfaces on it (a violation: they must not share a path).

```arc42
:::building-block
id: bb-alpha
title: Alpha
path: alpha
:::
```

### Alpha interface

The contract of alpha, defined in a file of the alpha package.

```arc42
:::interface
id: if-alpha
title: Alpha interface
provider: bb-alpha
path: alpha/contract.go
:::
```

### Alpha twin interface

A second interface on the same contract file. Violation: two elements share a path.

```arc42
:::interface
id: if-alpha-twin
title: Alpha twin interface
provider: bb-alpha
path: alpha/contract.go
:::
```

## Beta

Beta requires the alpha interface but uses the inside of alpha (alpha/inner) instead, and never
imports the contract package. Two violations.

```arc42
:::building-block
id: bb-beta
title: Beta
path: beta
requires: if-alpha
:::
```

### Beta interface

Its path lies outside its provider, on the path of gamma. Violation.

```arc42
:::interface
id: if-beta
title: Beta interface
provider: bb-beta
path: gamma
:::
```

## Gamma

Gamma uses the package of alpha without requiring it (violation) and the package of the omega
interface it requires (allowed).

```arc42
:::building-block
id: bb-gamma
title: Gamma
path: gamma
requires: if-omega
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

Omega is a parent. Its interface crosses its boundary and is realized by its child one.

```arc42
:::building-block
id: bb-omega
title: Omega
path: omega
:::
```

### Omega interface

Realized by one; its contract file lies inside the package of one.

```arc42
:::interface
id: if-omega
title: Omega interface
provider: bb-omega
path: omega/one/contract.go
x-realized-by: bb-one
:::
```

### Bad interface

Names a realizer that is not a child of omega (violation). Its path is the path of its provider,
which is allowed: an interface may be the package of its provider.

```arc42
:::interface
id: if-bad
title: Bad interface
provider: bb-omega
path: omega
x-realized-by: bb-alpha
:::
```

### One

Realizes the omega interface. Its package holds the contract file.

```arc42
:::building-block
id: bb-one
title: One
parent: bb-omega
path: omega/one
:::
```

### Two

Uses the package of one without requiring it. Violation.

```arc42
:::building-block
id: bb-two
title: Two
parent: bb-omega
path: omega/two
:::
```

## Pure

A pure building block. Its package imports a third-party package: a purity violation. Its interface
points at a directory instead of a contract file: a model violation.

```arc42
:::building-block
id: bb-pure
title: Pure
technology: Go (pure)
path: pure
:::
```

### Dir interface

Its path is the directory pure/sub, not a .go contract file.

```arc42
:::interface
id: if-dir
title: Dir interface
provider: bb-pure
path: pure/sub
:::
```