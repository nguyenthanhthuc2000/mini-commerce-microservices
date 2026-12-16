export class ApiError extends Error {
  readonly code: string;
  readonly status: number;
  readonly details: Record<string, unknown>;

  constructor(
    code: string,
    message: string,
    status: number,
    details: Record<string, unknown> = {},
  ) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.status = status;
    this.details = details;
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

/** Reads the error envelope; anything else becomes a generic error. */
export function parseError(status: number | undefined, body: unknown): ApiError {
  if (status === undefined) {
    return new ApiError('NETWORK_ERROR', 'The server cannot be reached', 0);
  }
  const error = isRecord(body) ? body.error : undefined;
  if (isRecord(error) && typeof error.code === 'string' && typeof error.message === 'string') {
    const details = isRecord(error.details) ? error.details : {};
    return new ApiError(error.code, error.message, status, details);
  }
  return new ApiError('UNKNOWN_ERROR', 'Something went wrong', status);
}

const messages: Record<string, string> = {
  NETWORK_ERROR: 'The server cannot be reached. Check your connection and try again.',
  INVALID_CREDENTIALS: 'Email or password is incorrect.',
  EMAIL_TAKEN: 'This email is already registered.',
  TOO_MANY_REQUESTS: 'Too many attempts. Please wait a minute and try again.',
  NOT_FOUND: 'We could not find what you are looking for.',
  PRODUCT_NOT_FOUND: 'A product in your cart no longer exists. Remove it and try again.',
  PRODUCT_INACTIVE: 'A product in your cart is no longer sold. Remove it and try again.',
  FORBIDDEN: 'Your account is not allowed to do this.',
  STOCK_WOULD_BE_NEGATIVE: 'There are not that many units to remove.',
  ORDER_NOT_CANCELLABLE: 'This order can no longer be cancelled.',
  PRODUCT_SERVICE_UNAVAILABLE: 'Products cannot be checked right now. Please try again.',
  SERVICE_UNAVAILABLE: 'The service is temporarily unavailable. Please try again.',
};

/** Text for the user. Validation errors list the server's messages per field. */
export function errorText(error: unknown): string {
  if (!(error instanceof ApiError)) return 'Something went wrong. Please try again.';
  if (error.code === 'VALIDATION_ERROR') {
    const fields = Object.values(error.details)
      .flat()
      .filter((text) => typeof text === 'string');
    if (fields.length > 0) return fields.join(' ');
  }
  return messages[error.code] ?? 'Something went wrong. Please try again.';
}
