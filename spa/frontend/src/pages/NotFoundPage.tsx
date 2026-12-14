import {Link} from 'react-router';

export function NotFoundPage() {
  return (
    <section className="py-12 text-center">
      <h1 className="text-3xl font-bold">Page not found</h1>
      <p className="mt-2 text-base-content/70">
        There is nothing at this address.
      </p>
      <Link to="/" className="btn btn-primary mt-6">
        Back to notes
      </Link>
    </section>
  );
}
