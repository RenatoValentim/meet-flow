/** A JSON shape: checks a parsed value and carries, for the compiler, the type a conforming value has. */
export interface Shape<T> {
  readonly describe: string;
  readonly check: (value: unknown, path: string) => string[];
  readonly phantom?: T;
}

function kindOf(value: unknown): string {
  if (value === null) {
    return "null";
  }
  if (value === undefined) {
    return "nothing";
  }
  if (Array.isArray(value)) {
    return "a list";
  }
  return `a ${typeof value}`;
}

function primitive<T>(typeName: string, article: string): Shape<T> {
  return {
    describe: `${article} ${typeName}`,
    check: (value, path) => (typeof value === typeName ? [] : [`${path}: expected ${article} ${typeName}, got ${kindOf(value)}`]),
  };
}

export const text: Shape<string> = primitive("string", "a");
export const number: Shape<number> = primitive("number", "a");
export const flag: Shape<boolean> = primitive("boolean", "a");

export function oneOf<const V extends readonly string[]>(...values: V): Shape<V[number]> {
  const listed = values.map((value) => JSON.stringify(value)).join(", ");
  return {
    describe: `one of ${listed}`,
    check: (value, path) =>
      typeof value === "string" && values.includes(value)
        ? []
        : [`${path}: expected one of ${listed}, got ${typeof value === "string" ? JSON.stringify(value) : kindOf(value)}`],
  };
}

export function nullable<T>(inner: Shape<T>): Shape<T | null> {
  return {
    describe: `${inner.describe} or null`,
    check: (value, path) => {
      if (value === null) {
        return [];
      }
      const problems = inner.check(value, path);
      return problems.length === 0 ? [] : [`${path}: expected ${inner.describe} or null, got ${kindOf(value)}`];
    },
  };
}

export function listOf<T>(element: Shape<T>): Shape<T[]> {
  return {
    describe: "a list",
    check: (value, path) =>
      Array.isArray(value)
        ? (value as unknown[]).flatMap((item, index) => element.check(item, `${path}[${index}]`))
        : [`${path}: expected a list, got ${kindOf(value)}`],
  };
}

type Fields = Record<string, Shape<unknown>>;
type Inferred<F extends Fields> = { [K in keyof F]: F[K] extends Shape<infer T> ? T : never };
type ObjectOf<R extends Fields, O extends Fields> = Inferred<R> & Partial<Inferred<O>>;

type Flat<T> = { [K in keyof T]: T[K] };

/**
 * An object that has every required field and may have the optional ones. Fields the shape does not
 * name are allowed, so a provider can add a field without breaking a client that does not read it.
 */
export function object<R extends Fields>(required: R): Shape<Flat<Inferred<R>>>;
export function object<R extends Fields, O extends Fields>(required: R, optional: O): Shape<Flat<ObjectOf<R, O>>>;
export function object(required: Fields, optional?: Fields): Shape<unknown> {
  return objectShape(required, optional, false);
}

/** Like `object`, but a field the shape does not name is a problem: the API refuses unknown request fields. */
export function exactObject<R extends Fields>(required: R): Shape<Flat<Inferred<R>>>;
export function exactObject<R extends Fields, O extends Fields>(required: R, optional: O): Shape<Flat<ObjectOf<R, O>>>;
export function exactObject(required: Fields, optional?: Fields): Shape<unknown> {
  return objectShape(required, optional, true);
}

function objectShape(required: Fields, optional: Fields | undefined, exact: boolean): Shape<unknown> {
  return {
    describe: "an object",
    check: (value, path) => {
      if (typeof value !== "object" || value === null || Array.isArray(value)) {
        return [`${path}: expected an object, got ${kindOf(value)}`];
      }
      const record = value as Record<string, unknown>;
      const missing = Object.entries(required).flatMap(([name, shape]) =>
        name in record ? shape.check(record[name], `${path}.${name}`) : [`${path}.${name}: missing`],
      );
      const present = Object.entries(optional ?? {}).flatMap(([name, shape]) =>
        name in record ? shape.check(record[name], `${path}.${name}`) : [],
      );
      const unexpected = exact
        ? Object.keys(record)
            .filter((name) => !(name in required) && !(name in (optional ?? {})))
            .map((name) => `${path}.${name}: unexpected field`)
        : [];
      return [...missing, ...present, ...unexpected];
    },
  };
}

/** What is wrong with `value` against `shape`, one line per problem, `$` being the root. Empty when it conforms. */
export function violations(shape: Shape<unknown>, value: unknown): string[] {
  return shape.check(value, "$");
}
