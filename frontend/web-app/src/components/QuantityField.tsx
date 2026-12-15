interface Props {
  label: string;
  value: number;
  max: number;
  disabled?: boolean;
  onChange: (value: number) => void;
}

export function QuantityField({ label, value, max, disabled = false, onChange }: Props) {
  return (
    <div className="quantity" role="group" aria-label={`Choose ${label.toLowerCase()}`}>
      <button
        type="button"
        aria-label="One less"
        disabled={disabled || value <= 1}
        onClick={() => {
          onChange(value - 1);
        }}
      >
        −
      </button>
      <input
        type="number"
        aria-label={label}
        required
        min={1}
        max={max}
        value={value}
        disabled={disabled}
        onChange={(e) => {
          onChange(e.target.valueAsNumber || 1);
        }}
      />
      <button
        type="button"
        aria-label="One more"
        disabled={disabled || value >= max}
        onClick={() => {
          onChange(value + 1);
        }}
      >
        +
      </button>
    </div>
  );
}
