interface Props<T extends string> {
  options: readonly { value: T; label: string }[];
  value: T | null;
  onChange: (value: T | null) => void;
}

export function StatusFilter<T extends string>({ options, value, onChange }: Props<T>) {
  return (
    <div className="chips" role="group" aria-label="Status">
      {[{ value: null, label: 'All' }, ...options].map((option) => (
        <button
          key={option.value}
          type="button"
          aria-pressed={option.value === value}
          onClick={() => {
            onChange(option.value);
          }}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}
