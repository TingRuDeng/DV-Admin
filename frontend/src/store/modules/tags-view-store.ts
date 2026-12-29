import { getRouteCacheKey } from "@/utils/view-cache";
import {
  appendCachedTagView,
  createTagsViewChangeResult,
  keepOnlyCachedTagView,
  removeCachedTagView,
  syncUpdatedCachedTagView,
} from "./tags-view-cache-helpers";

export interface TagsViewChangeResult {
  visitedViews: TagView[];
  cachedViews?: string[];
}

export const useTagsViewStore = defineStore("tagsView", () => {
  const visitedViews = ref<TagView[]>([]);
  const cachedViews = ref<string[]>([]);
  const router = useRouter();
  const route = useRoute();

  function addVisitedView(view: TagView) {
    if (view.path.startsWith("/redirect")) {
      return;
    }
    if (visitedViews.value.some((v) => v.path === view.path)) {
      return;
    }
    if (view.affix) {
      visitedViews.value.unshift(view);
    } else {
      visitedViews.value.push(view);
    }
  }

  function addCachedView(view: TagView) {
    cachedViews.value = appendCachedTagView(cachedViews.value, view);
  }

  function delVisitedView(view: TagView) {
    return new Promise<TagView[]>((resolve) => {
      for (const [i, v] of visitedViews.value.entries()) {
        if (v.path === view.path) {
          visitedViews.value.splice(i, 1);
          break;
        }
      }
      resolve([...visitedViews.value]);
    });
  }

  function delCachedView(view: TagView) {
    return new Promise<string[]>((resolve) => {
      cachedViews.value = removeCachedTagView(cachedViews.value, view);
      resolve([...cachedViews.value]);
    });
  }
  function delOtherVisitedViews(view: TagView) {
    return new Promise<TagView[]>((resolve) => {
      visitedViews.value = visitedViews.value.filter((v) => {
        return v?.affix || v.path === view.path;
      });
      resolve([...visitedViews.value]);
    });
  }

  function delOtherCachedViews(view: TagView) {
    return new Promise<string[]>((resolve) => {
      cachedViews.value = keepOnlyCachedTagView(cachedViews.value, view);
      resolve([...cachedViews.value]);
    });
  }

  function removeCachedView(view: TagView) {
    cachedViews.value = removeCachedTagView(cachedViews.value, view);
  }

  function updateVisitedView(view: TagView) {
    const targetView = visitedViews.value.find((item) => item.path === view.path);
    if (!targetView) {
      return;
    }

    const previousView = { ...targetView };
    Object.assign(targetView, view);
    cachedViews.value = syncUpdatedCachedTagView(cachedViews.value, previousView, targetView);
  }

  /**
   * 拖拽排序后移动页签：固定页签始终排在最前面，非固定页签不能移到固定页签之前
   */
  function moveVisitedView(fromIndex: number, toIndex: number) {
    const views = visitedViews.value;
    if (fromIndex === toIndex || !views[fromIndex] || toIndex < 0 || toIndex >= views.length) {
      return false;
    }
    const moving = views[fromIndex];
    const affixCount = views.filter((view) => view.affix).length;
    if (moving.affix || toIndex < affixCount) {
      return false;
    }
    const next = [...views];
    next.splice(fromIndex, 1);
    next.splice(toIndex, 0, moving);
    visitedViews.value = next;
    return true;
  }

  function updateTagName(fullPath: string, title: string) {
    const tag = visitedViews.value.find((tag: TagView) => tag.fullPath === fullPath);

    if (tag) {
      tag.title = title;
    }
  }

  function addView(view: TagView) {
    addVisitedView(view);
    addCachedView(view);
  }

  function delView(view: TagView) {
    return new Promise<TagsViewChangeResult>((resolve) => {
      delVisitedView(view);
      delCachedView(view);
      resolve(createTagsViewChangeResult(visitedViews.value, cachedViews.value));
    });
  }

  function delOtherViews(view: TagView) {
    return new Promise<TagsViewChangeResult>((resolve) => {
      delOtherVisitedViews(view);
      delOtherCachedViews(view);
      resolve(createTagsViewChangeResult(visitedViews.value, cachedViews.value));
    });
  }

  function delLeftViews(view: TagView) {
    return new Promise<TagsViewChangeResult>((resolve) => {
      const currIndex = visitedViews.value.findIndex((v) => v.path === view.path);
      if (currIndex === -1) {
        resolve(createTagsViewChangeResult(visitedViews.value, cachedViews.value));
        return;
      }
      visitedViews.value = visitedViews.value.filter((item, index) => {
        if (index >= currIndex || item?.affix) {
          return true;
        }

        removeCachedView(item);
        return false;
      });
      resolve(createTagsViewChangeResult(visitedViews.value, cachedViews.value));
    });
  }

  function delRightViews(view: TagView) {
    return new Promise<TagsViewChangeResult>((resolve) => {
      const currIndex = visitedViews.value.findIndex((v) => v.path === view.path);
      if (currIndex === -1) {
        resolve(createTagsViewChangeResult(visitedViews.value, cachedViews.value));
        return;
      }
      visitedViews.value = visitedViews.value.filter((item, index) => {
        if (index <= currIndex || item?.affix) {
          return true;
        }
        removeCachedView(item);
        return false;
      });
      resolve(createTagsViewChangeResult(visitedViews.value, cachedViews.value));
    });
  }

  function delAllViews() {
    return new Promise<TagsViewChangeResult>((resolve) => {
      const affixTags = visitedViews.value.filter((tag) => tag?.affix);
      visitedViews.value = affixTags;
      cachedViews.value = [];
      resolve(createTagsViewChangeResult(visitedViews.value, cachedViews.value));
    });
  }

  // 认证重置专用：连固定页签一起清空，不保留上一账号的 affix 视图。
  function resetViews() {
    return new Promise<TagsViewChangeResult>((resolve) => {
      visitedViews.value = [];
      cachedViews.value = [];
      resolve(createTagsViewChangeResult(visitedViews.value, cachedViews.value));
    });
  }

  function delAllVisitedViews() {
    return new Promise<TagView[]>((resolve) => {
      const affixTags = visitedViews.value.filter((tag) => tag?.affix);
      visitedViews.value = affixTags;
      resolve([...visitedViews.value]);
    });
  }

  function delAllCachedViews() {
    return new Promise<string[]>((resolve) => {
      cachedViews.value = [];
      resolve([...cachedViews.value]);
    });
  }

  function closeCurrentView() {
    const tags: TagView = {
      name: route.name as string,
      title: route.meta.title as string,
      path: route.path,
      fullPath: route.fullPath,
      cacheKey: getRouteCacheKey(route),
      affix: route.meta?.affix,
      keepAlive: route.meta?.keepAlive,
      query: route.query,
    };
    delView(tags).then((res) => {
      if (isActive(tags)) {
        toLastView(res.visitedViews, tags);
      }
    });
  }

  function isActive(tag: TagView) {
    return tag.path === route.path;
  }

  function toLastView(visitedViews: TagView[], view?: TagView) {
    const latestView = visitedViews.slice(-1)[0];
    if (latestView && latestView.fullPath) {
      router.push(latestView.fullPath);
    } else {
      // now the default is to redirect to the home page if there is no tags-view,
      // you can adjust it according to your needs.
      if (view?.name === "Dashboard") {
        // to reload home page
        router.replace("/redirect" + view.fullPath);
      } else {
        router.push("/");
      }
    }
  }

  return {
    visitedViews,
    cachedViews,
    addVisitedView,
    addCachedView,
    delVisitedView,
    delCachedView,
    delOtherVisitedViews,
    delOtherCachedViews,
    updateVisitedView,
    addView,
    delView,
    delOtherViews,
    delLeftViews,
    delRightViews,
    delAllViews,
    resetViews,
    delAllVisitedViews,
    delAllCachedViews,
    closeCurrentView,
    isActive,
    toLastView,
    updateTagName,
    moveVisitedView,
  };
});
