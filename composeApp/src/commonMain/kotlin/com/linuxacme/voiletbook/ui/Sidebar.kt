package com.linuxacme.voiletbook.ui

import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.*
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.linuxacme.voiletbook.model.NavTab
import com.linuxacme.voiletbook.model.User
import com.linuxacme.voiletbook.theme.VoiletColors

@Composable
fun VoiletSidebar(
    expanded: Boolean,
    onToggleExpanded: () -> Unit,
    selectedTab: NavTab,
    onSelectTab: (NavTab) -> Unit,
    currentUser: User?,
    onUserCardClick: () -> Unit,
    onUploadClick: () -> Unit,
    modifier: Modifier = Modifier
) {
    val width by animateDpAsState(if (expanded) 248.dp else 74.dp)

    Row(modifier = modifier.fillMaxHeight()) {
        Column(
            modifier = Modifier
                .width(width)
                .fillMaxHeight()
                .background(VoiletColors.SidebarBg)
                .padding(horizontal = 12.dp, vertical = 16.dp),
            verticalArrangement = Arrangement.SpaceBetween
        ) {
            Column {
                // Brand Header + Collapse Toggle
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 4.dp, vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = if (expanded) Arrangement.SpaceBetween else Arrangement.Center
                ) {
                    if (expanded) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Box(
                                modifier = Modifier
                                    .size(30.dp)
                                    .clip(RoundedCornerShape(9.dp))
                                    .background(VoiletColors.Primary),
                                contentAlignment = Alignment.Center
                            ) {
                                Icon(VoiletIcons.BookOpen, null, tint = Color.White, modifier = Modifier.size(18.dp))
                            }
                            Spacer(Modifier.width(10.dp))
                            Text(
                                text = "VoiletBook",
                                style = MaterialTheme.typography.titleLarge,
                                color = VoiletColors.InkPrimary,
                                fontWeight = FontWeight.Bold
                            )
                        }
                    }
                    IconButton(onClick = onToggleExpanded, modifier = Modifier.size(32.dp)) {
                        Icon(
                            imageVector = if (expanded) VoiletIcons.ChevronLeft else VoiletIcons.ChevronRight,
                            contentDescription = if (expanded) "收起侧边栏" else "展开侧边栏",
                            tint = VoiletColors.InkSecondary
                        )
                    }
                }

                Spacer(Modifier.height(14.dp))

                // Top-left User Card (Login / Profile)
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(14.dp))
                        .background(VoiletColors.Surface)
                        .border(1.dp, VoiletColors.CardBorder, RoundedCornerShape(14.dp))
                        .clickable(onClick = onUserCardClick)
                        .padding(if (expanded) 10.dp else 8.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = if (expanded) Arrangement.Start else Arrangement.Center
                ) {
                    UserAvatarCircle(user = currentUser, size = if (expanded) 40.dp else 34.dp)
                    if (expanded) {
                        Spacer(Modifier.width(10.dp))
                        Column(modifier = Modifier.weight(1f)) {
                            if (currentUser != null) {
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(
                                        text = currentUser.displayName,
                                        style = MaterialTheme.typography.titleSmall,
                                        color = VoiletColors.InkPrimary,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                        modifier = Modifier.weight(1f, fill = false)
                                    )
                                    if (currentUser.isAdmin) {
                                        Spacer(Modifier.width(6.dp))
                                        Box(
                                            modifier = Modifier
                                                .clip(RoundedCornerShape(6.dp))
                                                .background(VoiletColors.PrimarySoft)
                                                .padding(horizontal = 5.dp, vertical = 1.dp)
                                        ) {
                                            Text("管理员", fontSize = 10.sp, color = VoiletColors.Primary, fontWeight = FontWeight.Bold)
                                        }
                                    }
                                }
                                Text(
                                    text = "@" + currentUser.username,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = VoiletColors.InkMuted,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            } else {
                                Text(
                                    text = "登录",
                                    style = MaterialTheme.typography.titleSmall,
                                    color = VoiletColors.Primary,
                                    fontWeight = FontWeight.SemiBold
                                )
                                Text(
                                    text = "同步收藏与阅读进度",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = VoiletColors.InkMuted,
                                    maxLines = 1
                                )
                            }
                        }
                    }
                }

                Spacer(Modifier.height(20.dp))

                // Navigation Items
                SidebarNavItem(
                    icon = VoiletIcons.Bookmark,
                    label = NavTab.Favorites.label,
                    selected = selectedTab == NavTab.Favorites,
                    expanded = expanded,
                    onClick = { onSelectTab(NavTab.Favorites) }
                )
                Spacer(Modifier.height(6.dp))
                SidebarNavItem(
                    icon = VoiletIcons.BookOpen,
                    label = NavTab.AllBooks.label,
                    selected = selectedTab == NavTab.AllBooks,
                    expanded = expanded,
                    onClick = { onSelectTab(NavTab.AllBooks) }
                )
                Spacer(Modifier.height(6.dp))
                SidebarNavItem(
                    icon = VoiletIcons.Shelves,
                    label = NavTab.Shelves.label,
                    selected = selectedTab == NavTab.Shelves,
                    expanded = expanded,
                    onClick = { onSelectTab(NavTab.Shelves) }
                )
                Spacer(Modifier.height(6.dp))
                if (currentUser?.isAdmin == true) {
                    SidebarNavItem(
                        icon = Icons.Rounded.AccountCircle,
                        label = NavTab.Users.label,
                        selected = selectedTab == NavTab.Users,
                        expanded = expanded,
                        onClick = { onSelectTab(NavTab.Users) }
                    )
                    Spacer(Modifier.height(6.dp))
                }
                SidebarNavItem(
                    icon = Icons.Rounded.Settings,
                    label = NavTab.Settings.label,
                    selected = selectedTab == NavTab.Settings,
                    expanded = expanded,
                    onClick = { onSelectTab(NavTab.Settings) }
                )
            }

            // Bottom-left Admin Upload Button (Admin ONLY)
            Column {
                if (currentUser?.isAdmin == true) {
                    Button(
                        onClick = onUploadClick,
                        modifier = Modifier.fillMaxWidth().height(46.dp),
                        shape = RoundedCornerShape(12.dp),
                        contentPadding = PaddingValues(horizontal = if (expanded) 16.dp else 0.dp),
                        colors = ButtonDefaults.buttonColors(containerColor = VoiletColors.Primary)
                    ) {
                        Icon(VoiletIcons.Upload, contentDescription = "上传书籍", modifier = Modifier.size(20.dp))
                        if (expanded) {
                            Spacer(Modifier.width(8.dp))
                            Text("上传书籍", fontWeight = FontWeight.SemiBold)
                        }
                    }
                }
            }
        }

        // Vertical Divider
        Box(modifier = Modifier.fillMaxHeight().width(1.dp).background(VoiletColors.SidebarBorder))
    }
}

@Composable
private fun SidebarNavItem(
    icon: ImageVector,
    label: String,
    selected: Boolean,
    expanded: Boolean,
    onClick: () -> Unit
) {
    val bg = if (selected) VoiletColors.PrimarySoft else Color.Transparent
    val fg = if (selected) VoiletColors.Primary else VoiletColors.InkSecondary

    Row(
        modifier = Modifier
            .fillMaxWidth()
            .height(44.dp)
            .clip(RoundedCornerShape(11.dp))
            .background(bg)
            .clickable(onClick = onClick)
            .padding(horizontal = if (expanded) 12.dp else 0.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = if (expanded) Arrangement.Start else Arrangement.Center
    ) {
        Icon(icon, contentDescription = label, tint = fg, modifier = Modifier.size(21.dp))
        if (expanded) {
            Spacer(Modifier.width(12.dp))
            Text(
                text = label,
                style = MaterialTheme.typography.titleSmall,
                color = fg,
                fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium
            )
        }
    }
}