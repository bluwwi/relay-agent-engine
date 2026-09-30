export function Badge({ value }: { value: string }) {
  return <span className={'badge ' + value}>{value}</span>
}
export function ErrorLine({ text }: { text: string }) {
  return text ? (
    <p className="error" role="alert">
      {text}
    </p>
  ) : null
}
