interface Props {
  title: string;
  description: string;
}

export function Placeholder({ title, description }: Props) {
  return (
    <div className="container">
      <h1 className="page-title">{title}</h1>
      <p className="subtitle">{description}</p>
    </div>
  );
}
