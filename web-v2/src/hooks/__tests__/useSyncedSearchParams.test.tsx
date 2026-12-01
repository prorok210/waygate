import { useState } from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Link, MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { describe, expect, it } from 'vitest';
import { useSyncedSearchParams } from '../useSyncedSearchParams';

function Harness() {
  const [searchParams, updateParams] = useSyncedSearchParams();
  const [unrelatedCount, setUnrelatedCount] = useState(0);
  const location = useLocation();

  return (
    <div>
      <div data-testid="search-str">{location.search}</div>
      <div data-testid="status-val">{searchParams.get('status') ?? 'none'}</div>
      <div data-testid="search-val">{searchParams.get('search') ?? 'none'}</div>
      <div data-testid="count-val">{unrelatedCount}</div>

      <button type="button" onClick={() => updateParams({ status: null })}>
        Clear Status
      </button>
      <button type="button" onClick={() => updateParams({ search: 'alice' })}>
        Set Search Alice
      </button>
      <button
        type="button"
        onClick={() => {
          updateParams({ status: null });
          setUnrelatedCount((c) => c + 1);
          updateParams({ search: 'alice' });
        }}
      >
        Back-To-Back With Urgent State
      </button>
      <button type="button" onClick={() => updateParams({ tab: 'rules' }, { replace: true })}>
        Replace Tab
      </button>
      <Link to="/test?status=active&page=2">External Link</Link>
    </div>
  );
}

describe('useSyncedSearchParams', () => {
  it('composes back-to-back updateParams calls without resurrecting cleared params during startTransition', async () => {
    render(
      <MemoryRouter initialEntries={['/test?status=disabled']}>
        <Routes>
          <Route path="/test" element={<Harness />} />
        </Routes>
      </MemoryRouter>,
    );

    expect(screen.getByTestId('status-val')).toHaveTextContent('disabled');

    const clearBtn = screen.getByRole('button', { name: 'Clear Status' });
    const searchBtn = screen.getByRole('button', { name: 'Set Search Alice' });

    // Fire two separate clicks synchronously before React commits the transition
    fireEvent.click(clearBtn);
    fireEvent.click(searchBtn);

    await waitFor(() => {
      expect(screen.getByTestId('search-str')).toHaveTextContent('?search=alice');
    });
    expect(screen.getByTestId('status-val')).toHaveTextContent('none');
    expect(screen.getByTestId('search-val')).toHaveTextContent('alice');
  });

  it('preserves pending ref across interleaved urgent state updates and syncs after external Link navigation', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter initialEntries={['/test?status=disabled']}>
        <Routes>
          <Route path="/test" element={<Harness />} />
        </Routes>
      </MemoryRouter>,
    );

    await user.click(screen.getByRole('button', { name: 'Back-To-Back With Urgent State' }));
    await waitFor(() => {
      expect(screen.getByTestId('search-str')).toHaveTextContent('?search=alice');
    });
    expect(screen.getByTestId('count-val')).toHaveTextContent('1');
    expect(screen.getByTestId('status-val')).toHaveTextContent('none');

    // External navigation via <Link>
    await user.click(screen.getByRole('link', { name: 'External Link' }));
    await waitFor(() => {
      expect(screen.getByTestId('search-str')).toHaveTextContent('?status=active&page=2');
    });

    // Subsequent updateParams composes onto the external navigation state
    await user.click(screen.getByRole('button', { name: 'Replace Tab' }));
    await waitFor(() => {
      expect(screen.getByTestId('search-str')).toHaveTextContent('?status=active&page=2&tab=rules');
    });
  });
});
