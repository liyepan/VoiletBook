<script setup>
import BookCover from "./BookCover.vue";
import { formatSize } from "../api.js";

defineProps({
  book: { type: Object, required: true },
  canDelete: { type: Boolean, default: false },
});
defineEmits(["open", "favorite", "delete"]);
</script>

<template>
  <div class="row book-row" @click="$emit('open')">
    <BookCover :book="book" mini />
    <div class="row-main">
      <div class="row-title" :title="book.title">{{ book.title }}</div>
      <div class="meta">
        <span class="chip primary">{{ (book.format || "").toUpperCase() }}</span>
        <span v-if="book.shelf_name" class="chip">{{ book.shelf_name }}</span>
        <span v-if="book.author">{{ book.author }}</span>
        <span style="color:var(--ink-3)">{{ formatSize(book.file_size) }}</span>
      </div>
    </div>
    <div class="book-actions">
      <button type="button" class="star-btn" :class="{ on: book.is_favorite }" @click.stop="$emit('favorite')"
              :title="book.is_favorite ? '取消收藏' : '加入收藏'"
              :aria-label="book.is_favorite ? '取消收藏' : '加入收藏'"
              :aria-pressed="!!book.is_favorite">
        <svg v-if="book.is_favorite" viewBox="0 0 24 24" width="26" height="26" fill="currentColor"><path d="M12 17.27 18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z"/></svg>
        <svg v-else viewBox="0 0 24 24" width="26" height="26" fill="currentColor"><path d="M22 9.24l-7.19-.62L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21 12 17.27 18.18 21l-1.63-7.03L22 9.24zM12 15.4l-3.76 2.27 1-4.28-3.32-2.88 4.38-.38L12 6.1l1.71 4.04 4.38.38-3.32 2.88 1 4.28L12 15.4z"/></svg>
      </button>
      <button v-if="canDelete" type="button" class="book-delete-btn" @click.stop="$emit('delete')" title="删除书籍" aria-label="删除书籍">
        <svg viewBox="0 0 24 24" width="21" height="21" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18M8 6V4h8v2m3 0-1 14H6L5 6m4 4v6m6-6v6"/></svg>
      </button>
    </div>
  </div>
</template>
