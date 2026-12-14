import {Route, Routes} from 'react-router';
import {Layout} from './components/Layout';
import {NotesPage} from './pages/NotesPage';
import {NotFoundPage} from './pages/NotFoundPage';

export function App() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<NotesPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  );
}
