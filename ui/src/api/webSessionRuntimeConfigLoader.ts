export type RuntimeConfigLoadOptions = {
  force?: boolean;
};

type RuntimeConfigFlight<T> = {
  force: boolean;
  promise: Promise<T>;
  replacement?: { value: T };
};

export function createRuntimeConfigRequestLoader<T>(
  ttlMs: number,
  now: () => number = () => Date.now(),
  shouldCache: (value: T) => boolean = () => true
) {
  let cached: { value: T; expiresAt: number } | null = null;
  let flight: RuntimeConfigFlight<T> | null = null;

  function load(
    fetchConfig: (force: boolean) => Promise<T>,
    options: RuntimeConfigLoadOptions = {}
  ): Promise<T> {
    const force = options.force === true;
    if (!force && cached && now() < cached.expiresAt) {
      return Promise.resolve(cached.value);
    }
    if (flight) {
      if (!force || flight.force) {
        return flight.promise;
      }
      return flight.promise.then(
        () => load(fetchConfig, { force: true }),
        () => load(fetchConfig, { force: true })
      );
    }

    const active: RuntimeConfigFlight<T> = {
      force,
      promise: Promise.resolve()
        .then(() => fetchConfig(force))
        .then(
          value => {
            if (active.replacement) return active.replacement.value;
            cache(value);
            return value;
          },
          error => {
            if (active.replacement) return active.replacement.value;
            throw error;
          }
        )
        .finally(() => {
          if (flight === active) flight = null;
        }),
    };
    flight = active;
    return active.promise;
  }

  function cache(value: T) {
    cached = shouldCache(value) ? { value, expiresAt: now() + Math.max(0, ttlMs) } : null;
  }

  function seed(value: T) {
    // A reset supersedes requests issued with the previous credentials.
    if (flight) {
      flight.replacement = { value };
      flight = null;
    }
    cache(value);
  }

  return { load, seed };
}
