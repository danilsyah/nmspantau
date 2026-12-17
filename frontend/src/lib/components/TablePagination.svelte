<script lang="ts">
	type PageToken = number | 'ellipsis-left' | 'ellipsis-right';

	let {
		totalItems,
		page = $bindable(1),
		pageSize = $bindable(25),
		pageSizeOptions = [10, 25, 50, 100],
		itemLabel = 'data'
	}: {
		totalItems: number;
		page?: number;
		pageSize?: number;
		pageSizeOptions?: number[];
		itemLabel?: string;
	} = $props();

	const totalPages = $derived(Math.max(1, Math.ceil(totalItems / Math.max(1, pageSize))));
	const currentPage = $derived(Math.min(Math.max(1, page), totalPages));
	const startIndex = $derived(totalItems === 0 ? 0 : (currentPage - 1) * pageSize + 1);
	const endIndex = $derived(Math.min(totalItems, currentPage * pageSize));

	const pageTokens = $derived.by<PageToken[]>(() => {
		if (totalPages <= 7) {
			return Array.from({ length: totalPages }, (_, index) => index + 1);
		}

		const tokens: PageToken[] = [1];
		const windowStart = Math.max(2, currentPage - 1);
		const windowEnd = Math.min(totalPages - 1, currentPage + 1);

		if (windowStart > 2) {
			tokens.push('ellipsis-left');
		}
		for (let num = windowStart; num <= windowEnd; num += 1) {
			tokens.push(num);
		}
		if (windowEnd < totalPages - 1) {
			tokens.push('ellipsis-right');
		}
		tokens.push(totalPages);
		return tokens;
	});

	function goToPage(target: number) {
		page = Math.min(Math.max(1, target), totalPages);
	}

	function handlePageSizeChange(event: Event) {
		const nextSize = Number((event.currentTarget as HTMLSelectElement).value);
		if (!Number.isNaN(nextSize) && nextSize > 0) {
			pageSize = nextSize;
			page = 1;
		}
	}
</script>

{#if totalItems > 0}
	<nav class="table-pagination" aria-label={`Navigasi halaman tabel ${itemLabel}`}>
		<div class="pagination-info">
			<span>
				Menampilkan <strong>{startIndex}–{endIndex}</strong> dari <strong>{totalItems}</strong>
				{itemLabel}
			</span>
			<label class="pagination-size">
				<span>Per halaman</span>
				<select
					value={pageSize}
					onchange={handlePageSizeChange}
					aria-label={`Jumlah ${itemLabel} per halaman`}
				>
					{#each pageSizeOptions as option (option)}
						<option value={option}>{option}</option>
					{/each}
				</select>
			</label>
		</div>

		<div class="pagination-controls">
			<button
				type="button"
				class="page-btn"
				disabled={currentPage <= 1}
				onclick={() => goToPage(currentPage - 1)}
				aria-label="Halaman sebelumnya"
			>
				‹ Sebelumnya
			</button>

			<div class="page-numbers">
				{#each pageTokens as token (token)}
					{#if typeof token === 'number'}
						<button
							type="button"
							class="page-btn page-num"
							class:active={token === currentPage}
							aria-current={token === currentPage ? 'page' : undefined}
							onclick={() => goToPage(token)}
						>
							{token}
						</button>
					{:else}
						<span class="page-ellipsis" aria-hidden="true">…</span>
					{/if}
				{/each}
			</div>

			<button
				type="button"
				class="page-btn"
				disabled={currentPage >= totalPages}
				onclick={() => goToPage(currentPage + 1)}
				aria-label="Halaman berikutnya"
			>
				Berikutnya ›
			</button>
		</div>
	</nav>
{/if}
