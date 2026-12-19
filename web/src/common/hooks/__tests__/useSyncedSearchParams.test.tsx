import { useState } from 'react';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Link, useLocation } from '@tanstack/react-router';
import { describe, expect, it } from 'vitest';
import { TestMemoryRouter } from '@/test/TestMemoryRouter';
import { useSyncedSearchParams } from '../useSyncedSearchParams';

function Harness() {
  const [searchParams, updateParams] = useSyncedSearchParams();
  const [unrelatedCount, setUnrelatedCount] = useState(0);
  const location = useLocation();

  return (
    <div>
      <div data-testid="search-str">{location.searchStr}</div>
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
      <Link to="/test" search={{ status: 'active', page: '2' }}>
        External Link
      </Link>
    </div>
  );
}

describe('useSyncedSearchParams', () => {
  it('composes back-to-back updateParams calls without resurrecting cleared params during startTransition', async () => {
    render(
      <TestMemoryRouter
        initialEntries={['/test?status=disabled']}
        routes={[{ path: '/test', element: <Harness /> }]}
      />,
    );

    expect(screen.getByTestId('status-val')).toHaveTextContent('disabled');

    const clearBtn = screen.getByRole('button', { name: 'Clear Status' });
    const searchBtn = screen.getByRole('button', { name: 'Set Search Alice' });

    fireEvent.click(clearBtn);
    fireEvent.click(searchBtn);

    await waitFor(() => {
      expect(screen.getByTestId('search-str')).toHaveTextContent('?search=alice');
    });
    expect(screen.getByTestId('status-val')).toHaveTextContent('none');
    expect(screen.getByTestId('search-val')).toHaveTextContent('alice');
  });

  it('preserves pending ref across interleaved urgent state updates and syncs after external Link navigation', async () => {
    const user = userEvent.setup({ delay: null });
    render(
      <TestMemoryRouter
        initialEntries={['/test?status=disabled']}
        routes={[{ path: '/test', element: <Harness /> }]}
      />,
    );

    await user.click(screen.getByRole('button', { name: 'Back-To-Back With Urgent State' }));
    await waitFor(() => {
      expect(screen.getByTestId('search-str')).toHaveTextContent('?search=alice');
    });
    expect(screen.getByTestId('count-val')).toHaveTextContent('1');
    expect(screen.getByTestId('status-val')).toHaveTextContent('none');

    await user.click(screen.getByRole('link', { name: 'External Link' }));
    await waitFor(() => {
      expect(screen.getByTestId('search-str')).toHaveTextContent('?status=active&page=2');
    });

    await user.click(screen.getByRole('button', { name: 'Replace Tab' }));
    await waitFor(() => {
      expect(screen.getByTestId('search-str')).toHaveTextContent('?status=active&page=2&tab=rules');
    });
  });
});
