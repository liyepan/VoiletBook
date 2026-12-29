<script setup>
import { computed, ref } from "vue";
import { getToken } from "../api.js";

const props = defineProps({
  book: { type: Object, required: true },
  mini: { type: Boolean, default: false },
});
defineEmits(["open"]);

const palettes = [
  ["#4A3B8C", "#2B2058"], ["#265A4A", "#16382E"], ["#7D2E3B", "#4B1821"], ["#26426B", "#162844"],
  ["#9E5236", "#66311E"], ["#285F6B", "#173A42"], ["#8C6828", "#573E14"], ["#59385C", "#361F38"],
];
const failed = ref("");
const source = computed(() => {
  const b = props.book;
  if (!b.cover_url || !["pdf", "epub"].includes(b.format)) return "";
  const token = getToken();
  if (!token) return "";
  return b.cover_url + "&token=" + encodeURIComponent(token);
});
const showImage = computed(() => !!source.value && failed.value !== source.value);
const loaded = ref("");
const imageReady = computed(() => showImage.value && loaded.value === source.value);
const background = computed(() => {
  const b = props.book;
  let h = 0;
  const s = b.title || "";
  for (let i = 0; i < s.length; i++) h = (h * 31 + s.charCodeAt(i)) | 0;
  h = Math.abs(h * 31 + (b.id | 0));
  const p = palettes[h % palettes.length];
  return { background: "linear-gradient(180deg, " + p[0] + ", " + p[1] + ")" };
});
</script>

<template>
  <div v-if="mini" class="mini" :style="background">
    <template v-if="!imageReady">
      <div class="spine"></div>
      <div class="mt"><b>{{ (book.title || "").slice(0, 4) }}</b><small>{{ (book.format || "").toUpperCase() }}</small></div>
    </template>
    <img v-if="showImage" :key="source" class="real-cover" :class="{ ready: imageReady }" :src="source" alt="" loading="lazy" draggable="false"
         @load="loaded = source" @error="failed = source" />
  </div>
  <div v-else class="cover-item" :title="book.title" @click="$emit('open')">
    <div class="cover" :class="{ 'has-real-cover': imageReady }" :style="background">
      <template v-if="!imageReady">
        <div class="spine"></div>
        <div class="frame">
          <span class="fmt-pill">{{ (book.format || "").toUpperCase() }}</span>
          <div class="title-wrap">
            <div class="ctitle">{{ book.title }}</div>
            <div v-if="book.author" class="cauthor">{{ book.author }}</div>
          </div>
          <div v-if="book.shelf_name" class="cshelf">{{ book.shelf_name }}</div>
        </div>
      </template>
      <img v-if="showImage" :key="source" class="real-cover" :class="{ ready: imageReady }" :src="source" alt="" loading="lazy" draggable="false"
           @load="loaded = source" @error="failed = source" />
      <svg v-if="book.is_favorite" class="star" viewBox="0 0 24 24" fill="currentColor"><path d="M12 17.27 18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z"/></svg>
      <div v-if="book.progress > 0.01" class="progress"><i :style="{ width: Math.min(100, book.progress * 100) + '%' }"></i></div>
    </div>
    <div class="cover-caption">{{ book.title }}</div>
  </div>
</template>
