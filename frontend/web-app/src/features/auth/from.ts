interface FromState {
  from: string;
}

/** The page a visitor wanted before being sent to the login page. */
export function hasFrom(state: unknown): state is FromState {
  return (
    typeof state === 'object' && state !== null && 'from' in state && typeof state.from === 'string'
  );
}
